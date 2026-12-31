package repos

import (
	"context"
	"fmt"
	"time"

	"entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/sqlgraph"
	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	ds "github.com/Jiruu246/rms/internal/data_structures"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/ent/category"
	"github.com/Jiruu246/rms/internal/ent/menuitem"
	"github.com/Jiruu246/rms/internal/ent/modifier"
	"github.com/Jiruu246/rms/internal/ent/predicate"
	"github.com/Jiruu246/rms/internal/ent/restaurant"
	"github.com/Jiruu246/rms/pkg/pagination"
	"github.com/google/uuid"
)

// menuItemListSort is the only order menu items are listed in: newest first.
// TODO: let clients choose the order once sorting is designed.
var menuItemListSort = []pagination.SortSpec{
	{Field: menuitem.FieldCreateTime, Desc: true},
}

var menuItemSortFields = map[string]pagination.SortFieldSpec[*ent.MenuItem]{
	menuitem.FieldCreateTime: {
		Desc:    menuitem.ByCreateTime(sql.OrderDesc()),
		Extract: func(r *ent.MenuItem) any { return r.CreateTime },
		Eq:      func(v any) func(*sql.Selector) { return menuitem.CreateTimeEQ(v.(time.Time)) },
		Lt:      func(v any) func(*sql.Selector) { return menuitem.CreateTimeLT(v.(time.Time)) },
		Decode: func(v any) (any, error) {
			s, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("create_time: expected string, got %T", v)
			}
			return time.Parse(time.RFC3339Nano, s)
		},
	},
}

// menuItemImageSlots is the only place that knows which column stores each menu
// item image slot; the shared swap logic lives in media_slots.go. Deleted items
// are excluded from both the read and the write.
var menuItemImageSlots = mediaSlotTable[dto.MenuItemImageSlot, *ent.MenuItem, *ent.MenuItemMutation]{
	entity: "menu item",
	columns: map[dto.MenuItemImageSlot]mediaSlotColumn[*ent.MenuItem, *ent.MenuItemMutation]{
		dto.MenuItemImageSlotMain: {
			get:   func(m *ent.MenuItem) *uuid.UUID { return m.ImageMediaAssetID },
			set:   (*ent.MenuItemMutation).SetImageMediaAssetID,
			clear: (*ent.MenuItemMutation).ClearImageMediaAssetID,
		},
	},
	load: func(ctx context.Context, c *ent.Client, id uuid.UUID) (*ent.MenuItem, error) {
		return c.MenuItem.Query().
			Where(menuitem.IDEQ(id), menuitem.DeletedAtIsNil()).
			Only(ctx)
	},
	update: func(c *ent.Client, id uuid.UUID) entityUpdater[*ent.MenuItem, *ent.MenuItemMutation] {
		return c.MenuItem.UpdateOneID(id).Where(menuitem.DeletedAtIsNil())
	},
}

type ItemModifierPair struct {
	MenuItemID       uuid.UUID
	ModifierOptionID uuid.UUID
}

type MenuItemQueryOptions func(*ent.MenuItemQuery)

func WithModifiers(opts ...ModifierQueryOptions) MenuItemQueryOptions {
	return func(query *ent.MenuItemQuery) {
		query.WithModifiers(func(mq *ent.ModifierQuery) {
			mq.Where(modifier.DeletedAtIsNil()).
				Order(ent.Asc(modifier.FieldName, modifier.FieldID))
			for _, opt := range opts {
				opt(mq)
			}
		})
	}
}

// MenuItemRepository soft-deletes menu items, because past orders reference
// them. Every method treats a deleted item as if it didn't exist.
type MenuItemRepository interface {
	Create(ctx context.Context, req *dto.CreateMenuItemRequest) (*dto.MenuItem, error)
	List(ctx context.Context, restaurantID uuid.UUID, req pagination.PageRequest) (*pagination.PageResponse[*dto.MenuItemListItem], error)
	GetByID(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, opts ...MenuItemQueryOptions) (*dto.MenuItem, error)
	GetByIDsStrict(ctx context.Context, ids ds.Set[uuid.UUID], opts ...MenuItemQueryOptions) (map[uuid.UUID]*dto.MenuItem, error)
	Update(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, req *dto.UpdateMenuItemRequest) (*dto.MenuItem, error)
	Delete(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) error
	AttachModifier(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, modifierID uuid.UUID) error
	DetachModifier(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, modifierID uuid.UUID) error
	GetAuthorizationResource(ctx context.Context, id uuid.UUID) (authz.Resource, error)
	GetImageAssetID(ctx context.Context, id uuid.UUID, slot dto.MenuItemImageSlot) (*uuid.UUID, error)
	SwapImage(ctx context.Context, id uuid.UUID, slot dto.MenuItemImageSlot, assetID *uuid.UUID) (previous *uuid.UUID, err error)
	// FindUnavailableMenuItemsByIDsAndRestaurant(ctx context.Context, ids []uuid.UUID, restaurantID uuid.UUID) ([]uuid.UUID, error)
	// FindUnavailableModifierOptionsForMenuItems(ctx context.Context, pairs []ItemModifierPair) ([]ItemModifierPair, error)
}

type menuItemRepository struct {
	client             *ent.Client
	mediaPublicBaseURL string
}

func NewEntMenuItemRepository(client *ent.Client, mediaPublicBaseURL string) MenuItemRepository {
	return &menuItemRepository{
		client:             client,
		mediaPublicBaseURL: mediaPublicBaseURL,
	}
}

func (r *menuItemRepository) Create(ctx context.Context, req *dto.CreateMenuItemRequest) (*dto.MenuItem, error) {
	create := r.client.MenuItem.Create().
		SetName(req.Name).
		SetDescription(req.Description).
		SetPrice(*req.Price).
		SetIsAvailable(req.IsAvailable).
		SetRestaurantID(req.RestaurantID).
		SetNillableCategoryID(req.CategoryID)
	item, err := create.Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create menu item: %w", err)
	}
	return r.mapToMenuItemResponse(item), nil
}

func (r *menuItemRepository) List(ctx context.Context, restaurantID uuid.UUID, req pagination.PageRequest) (*pagination.PageResponse[*dto.MenuItemListItem], error) {
	req.Sort = menuItemListSort

	q := r.client.MenuItem.Query().
		Where(menuitem.RestaurantIDEQ(restaurantID), menuitem.DeletedAtIsNil()).
		WithCategory(func(cq *ent.CategoryQuery) {
			cq.Select(category.FieldID, category.FieldName)
		})
	q.Select(
		menuitem.FieldID,
		menuitem.FieldName,
		menuitem.FieldPrice,
		menuitem.FieldIsAvailable,
		menuitem.FieldCreateTime, // the page cursor is built from it
	)

	page, err := pagination.Run(ctx, newMenuItemQueryExecutor(q), req, menuItemSortFields, func(r *ent.MenuItem) string {
		return r.ID.String()
	})
	if err != nil {
		return nil, err
	}

	data := make([]*dto.MenuItemListItem, len(page.Data))
	for i, item := range page.Data {
		data[i] = mapToMenuItemListItem(item)
	}

	return &pagination.PageResponse[*dto.MenuItemListItem]{
		Data:       data,
		NextCursor: page.NextCursor,
		PrevCursor: page.PrevCursor,
		HasMore:    page.HasMore,
	}, nil
}

// newMenuItemQueryExecutor wraps an *ent.MenuItemQuery for use with the
// pagination engine. Apply all business-logic filters to q before calling this.
func newMenuItemQueryExecutor(q *ent.MenuItemQuery) pagination.QueryExecutor[*ent.MenuItem] {
	return func(ctx context.Context, orders []func(*sql.Selector), cursorPred func(*sql.Selector), limit int) ([]*ent.MenuItem, error) {
		for _, o := range orders {
			q = q.Order(menuitem.OrderOption(o))
		}
		if cursorPred != nil {
			q = q.Where(predicate.MenuItem(cursorPred))
		}
		return q.Limit(limit).All(ctx)
	}
}

func mapToMenuItemListItem(item *ent.MenuItem) *dto.MenuItemListItem {
	listItem := &dto.MenuItemListItem{
		ID:          item.ID,
		Name:        item.Name,
		Price:       item.Price,
		IsAvailable: item.IsAvailable,
	}
	if item.Edges.Category != nil {
		listItem.Category = &dto.MenuItemCategory{
			ID:   item.Edges.Category.ID,
			Name: item.Edges.Category.Name,
		}
	}
	return listItem
}

func (r *menuItemRepository) GetByID(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, opts ...MenuItemQueryOptions) (*dto.MenuItem, error) {
	query := r.client.MenuItem.Query().
		Where(menuitem.IDEQ(id), menuitem.RestaurantIDEQ(restaurantID), menuitem.DeletedAtIsNil()).
		WithImageAsset()
	for _, opt := range opts {
		opt(query)
	}

	item, err := query.Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("menu item %s", id)
		}
		return nil, fmt.Errorf("failed to get menu item: %w", err)
	}
	return r.mapToMenuItemResponse(item), nil
}

func (r *menuItemRepository) GetByIDsStrict(ctx context.Context, ids ds.Set[uuid.UUID], opts ...MenuItemQueryOptions) (map[uuid.UUID]*dto.MenuItem, error) {
	query := r.client.MenuItem.
		Query().
		Where(menuitem.IDIn(ids.Items()...), menuitem.DeletedAtIsNil())

	for _, opt := range opts {
		opt(query)
	}

	items, err := query.All(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get menu items: %w", err)
	}
	if len(items) != ids.Size() {
		return nil, apperr.NotFound("one or more menu items")
	}
	responses := make(map[uuid.UUID]*dto.MenuItem, len(items))
	for _, item := range items {
		responses[item.ID] = r.mapToMenuItemResponse(item)
	}
	return responses, nil
}

// func (r *menuItemRepository) FindUnavailableMenuItemsByIDsAndRestaurant(ctx context.Context, ids []uuid.UUID, restaurantID uuid.UUID) ([]uuid.UUID, error) {
// 	menuitem, err := r.client.MenuItem.Query().
// 		Select(
// 			menuitem.FieldID,
// 		).
// 		Where(
// 			menuitem.IDIn(ids...),
// 			menuitem.Not(
// 				menuitem.And(
// 					menuitem.RestaurantIDEQ(restaurantID),
// 					menuitem.IsAvailableEQ(true),
// 				),
// 			),
// 		).All(ctx)

// 	if err != nil {
// 		return nil, fmt.Errorf("failed to find unavailable menu items: %w", err)
// 	}

// 	var unavailableIDs []uuid.UUID
// 	for _, item := range menuitem {
// 		unavailableIDs = append(unavailableIDs, item.ID)
// 	}
// 	return unavailableIDs, nil
// }

func (r *menuItemRepository) Update(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, req *dto.UpdateMenuItemRequest) (*dto.MenuItem, error) {
	update := r.client.MenuItem.UpdateOneID(id).
		Where(menuitem.RestaurantIDEQ(restaurantID), menuitem.DeletedAtIsNil())
	if req.Name != nil {
		update.SetName(*req.Name)
	}
	if req.Description != nil {
		update.SetDescription(*req.Description)
	}
	if req.Price != nil {
		update.SetPrice(*req.Price)
	}
	if req.IsAvailable != nil {
		update.SetIsAvailable(*req.IsAvailable)
	}
	if req.CategoryID.Set {
		if req.CategoryID.Value != nil {
			update.SetCategoryID(*req.CategoryID.Value)
		} else {
			update.ClearCategoryID()
		}
	}
	updated, err := update.Save(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("menu item %s", id)
		}
		return nil, fmt.Errorf("failed to update menu item: %w", err)
	}
	return r.GetByID(ctx, restaurantID, updated.ID)
}

func (r *menuItemRepository) GetImageAssetID(ctx context.Context, id uuid.UUID, slot dto.MenuItemImageSlot) (*uuid.UUID, error) {
	return menuItemImageSlots.current(ctx, r.client, id, slot)
}

func (r *menuItemRepository) SwapImage(ctx context.Context, id uuid.UUID, slot dto.MenuItemImageSlot, assetID *uuid.UUID) (*uuid.UUID, error) {
	return menuItemImageSlots.swap(ctx, r.client, id, slot, assetID)
}

// Delete soft-deletes the item. It leaves the image columns alone, so an image
// attached while the item is being deleted can still be traced from its row.
func (r *menuItemRepository) Delete(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) error {
	err := clientFromContext(ctx, r.client).MenuItem.
		UpdateOneID(id).
		Where(menuitem.RestaurantIDEQ(restaurantID), menuitem.DeletedAtIsNil()).
		SetDeletedAt(time.Now()).
		Exec(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return apperr.NotFound("menu item %s", id)
		}
		return fmt.Errorf("failed to delete menu item: %w", err)
	}
	return nil
}

// AttachModifier does nothing if the modifier is already attached. The caller
// must check that the modifier belongs to the same restaurant.
func (r *menuItemRepository) AttachModifier(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, modifierID uuid.UUID) error {
	err := r.client.MenuItem.
		UpdateOneID(id).
		Where(menuitem.RestaurantIDEQ(restaurantID), menuitem.DeletedAtIsNil()).
		AddModifierIDs(modifierID).
		Exec(ctx)
	if err != nil {
		if sqlgraph.IsUniqueConstraintError(err) {
			return nil
		}
		if ent.IsNotFound(err) {
			return apperr.NotFound("menu item %s", id)
		}
		return fmt.Errorf("failed to attach modifier to menu item: %w", err)
	}
	return nil
}

// DetachModifier does nothing if the modifier isn't attached.
func (r *menuItemRepository) DetachModifier(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, modifierID uuid.UUID) error {
	err := r.client.MenuItem.
		UpdateOneID(id).
		Where(menuitem.RestaurantIDEQ(restaurantID), menuitem.DeletedAtIsNil()).
		RemoveModifierIDs(modifierID).
		Exec(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return apperr.NotFound("menu item %s", id)
		}
		return fmt.Errorf("failed to detach modifier from menu item: %w", err)
	}
	return nil
}

func (r *menuItemRepository) GetAuthorizationResource(ctx context.Context, id uuid.UUID) (authz.Resource, error) {
	rest, err := r.client.MenuItem.
		Query().
		Where(menuitem.IDEQ(id), menuitem.DeletedAtIsNil()).
		QueryRestaurant().
		Select(restaurant.FieldID, restaurant.FieldOwnerID).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return authz.Resource{}, apperr.NotFound("menu item %s", id)
		}
		return authz.Resource{}, fmt.Errorf("failed to get menu item: %w", err)
	}

	return authz.Resource{
		RestaurantID: rest.ID,
		OwnerUserID:  rest.OwnerID,
	}, nil
}

func (r *menuItemRepository) mapToMenuItemResponse(item *ent.MenuItem) *dto.MenuItem {
	var modifiers []dto.Modifier

	if item.Edges.Modifiers != nil {
		modifiers = make([]dto.Modifier, len(item.Edges.Modifiers))
		for i, mod := range item.Edges.Modifiers {
			modifiers[i] = *mapToModifier(mod)
		}
	}

	// ent reads a NULL category_id as uuid.Nil.
	var categoryID *uuid.UUID
	if item.CategoryID != uuid.Nil {
		categoryID = &item.CategoryID
	}

	return &dto.MenuItem{
		ID:           item.ID,
		Name:         item.Name,
		Description:  item.Description,
		Price:        item.Price,
		IsAvailable:  item.IsAvailable,
		RestaurantID: item.RestaurantID,
		CategoryID:   categoryID,
		ImageURL:     buildAssetURL(r.mediaPublicBaseURL, item.Edges.ImageAsset),
		Modifiers:    modifiers,
	}
}
