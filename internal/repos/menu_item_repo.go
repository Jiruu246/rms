package repos

import (
	"context"
	"fmt"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/Jiruu246/rms/internal/apperr"
	"github.com/Jiruu246/rms/internal/authz"
	ds "github.com/Jiruu246/rms/internal/data_structures"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/ent/menuitem"
	"github.com/Jiruu246/rms/internal/ent/predicate"
	"github.com/Jiruu246/rms/internal/ent/restaurant"
	"github.com/Jiruu246/rms/pkg/pagination"
	"github.com/google/uuid"
)

// menuItemSortFields declares the sortable fields for MenuItem pagination.
// "id" is NOT listed here — the engine appends it automatically as a tie-breaker.
// Each new sortable field also needs a composite DB index
// (restaurant_id, field, id).
var menuItemSortFields = map[string]pagination.SortFieldSpec[*ent.MenuItem]{
	menuitem.FieldCreateTime: {
		Asc:     menuitem.ByCreateTime(sql.OrderAsc()),
		Desc:    menuitem.ByCreateTime(sql.OrderDesc()),
		Extract: func(r *ent.MenuItem) any { return r.CreateTime },
		Eq:      func(v any) func(*sql.Selector) { return menuitem.CreateTimeEQ(v.(time.Time)) },
		Lt:      func(v any) func(*sql.Selector) { return menuitem.CreateTimeLT(v.(time.Time)) },
		Gt:      func(v any) func(*sql.Selector) { return menuitem.CreateTimeGT(v.(time.Time)) },
		Decode: func(v any) (any, error) {
			s, ok := v.(string)
			if !ok {
				return nil, fmt.Errorf("create_time: expected string, got %T", v)
			}
			t, err := time.Parse(time.RFC3339Nano, s)
			if err != nil {
				return nil, fmt.Errorf("create_time: %w", err)
			}
			return t, nil
		},
	},
}

// menuItemDefaultSort lists the newest items first.
var menuItemDefaultSort = []pagination.SortSpec{
	{Field: menuitem.FieldCreateTime, Desc: true},
}

type ItemModifierPair struct {
	MenuItemID       uuid.UUID
	ModifierOptionID uuid.UUID
}

type MenuItemQueryOptions func(*ent.MenuItemQuery)

func WithModifierOptions() MenuItemQueryOptions {
	return func(query *ent.MenuItemQuery) {
		query.WithModifiers()
	}
}

type MenuItemRepository interface {
	Create(ctx context.Context, req *dto.CreateMenuItemRequest) (*dto.MenuItem, error)
	List(ctx context.Context, restaurantID uuid.UUID, req pagination.PageRequest) (*pagination.PageResponse[*dto.MenuItemListItem], error)
	GetByID(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) (*dto.MenuItem, error)
	GetByIDsStrict(ctx context.Context, ids ds.Set[uuid.UUID], opts ...MenuItemQueryOptions) (map[uuid.UUID]*dto.MenuItem, error)
	Update(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID, req *dto.UpdateMenuItemRequest) (*dto.MenuItem, error)
	Delete(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) error
	GetAuthorizationResource(ctx context.Context, id uuid.UUID) (authz.Resource, error)
	// FindUnavailableMenuItemsByIDsAndRestaurant(ctx context.Context, ids []uuid.UUID, restaurantID uuid.UUID) ([]uuid.UUID, error)
	// FindUnavailableModifierOptionsForMenuItems(ctx context.Context, pairs []ItemModifierPair) ([]ItemModifierPair, error)
}

type menuItemRepository struct {
	client *ent.Client
}

func NewEntMenuItemRepository(client *ent.Client) MenuItemRepository {
	return &menuItemRepository{client: client}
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
	return mapToMenuItemResponse(item), nil
}

func (r *menuItemRepository) List(ctx context.Context, restaurantID uuid.UUID, req pagination.PageRequest) (*pagination.PageResponse[*dto.MenuItemListItem], error) {
	if len(req.Sort) == 0 {
		req.Sort = menuItemDefaultSort
	}

	q := r.client.MenuItem.Query().
		Where(menuitem.RestaurantIDEQ(restaurantID)).
		WithCategory()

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

func (r *menuItemRepository) GetByID(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) (*dto.MenuItem, error) {
	item, err := r.client.MenuItem.Query().
		Where(menuitem.IDEQ(id), menuitem.RestaurantIDEQ(restaurantID)).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, apperr.NotFound("menu item %s", id)
		}
		return nil, fmt.Errorf("failed to get menu item: %w", err)
	}
	return mapToMenuItemResponse(item), nil
}

func (r *menuItemRepository) GetByIDsStrict(ctx context.Context, ids ds.Set[uuid.UUID], opts ...MenuItemQueryOptions) (map[uuid.UUID]*dto.MenuItem, error) {
	query := r.client.MenuItem.
		Query().
		Where(menuitem.IDIn(ids.Items()...))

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
		responses[item.ID] = mapToMenuItemResponse(item)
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
	update := r.client.MenuItem.UpdateOneID(id).Where(menuitem.RestaurantIDEQ(restaurantID))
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
	return mapToMenuItemResponse(updated), nil
}

func (r *menuItemRepository) Delete(ctx context.Context, restaurantID uuid.UUID, id uuid.UUID) error {
	err := r.client.MenuItem.
		DeleteOneID(id).
		Where(menuitem.RestaurantIDEQ(restaurantID)).
		Exec(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return apperr.NotFound("menu item %s", id)
		}
		if ent.IsConstraintError(err) {
			return apperr.Conflict("This item is part of existing orders and can't be deleted. Mark it as unavailable instead.")
		}
		return fmt.Errorf("failed to delete menu item: %w", err)
	}
	return nil
}

func (r *menuItemRepository) GetAuthorizationResource(ctx context.Context, id uuid.UUID) (authz.Resource, error) {
	rest, err := r.client.MenuItem.
		Query().
		Where(menuitem.IDEQ(id)).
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
		Type:         authz.ResourceMenuItem,
		ID:           id,
		RestaurantID: rest.ID,
		OwnerUserID:  rest.OwnerID,
	}, nil
}

func mapToMenuItemResponse(item *ent.MenuItem) *dto.MenuItem {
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
		Modifiers:    modifiers,
	}
}
