package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/Jiruu246/rms/internal/apperr"
	ds "github.com/Jiruu246/rms/internal/data_structures"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/google/uuid"
)

type CreateOrderInput struct {
	OrderType    dto.OrderType
	RestaurantID uuid.UUID
	OrderItems   []OrderItemInput
}

type ModifierOptionInput struct {
	ModifierOptionID uuid.UUID
	Quantity         int
}

type OrderItemInput struct {
	MenuItemID         uuid.UUID
	Quantity           int
	SpecialInstruction string
	ModifierOptions    []ModifierOptionInput
}

type OrderService interface {
	Create(ctx context.Context, input CreateOrderInput) (*dto.Order, error)
	GetByID(ctx context.Context, id uuid.UUID) (*dto.Order, error)
	GetAllByRestaurant(ctx context.Context, restaurantID uuid.UUID) ([]*dto.Order, error)
	Update(ctx context.Context, id uuid.UUID, req *dto.UpdateOrderRequest) (*dto.Order, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type orderService struct {
	transactor         repos.Transactor
	OrderRepo          repos.OrderRepository
	MenuItemRepo       repos.MenuItemRepository
	ModifierOptionRepo repos.ModifierOptionRepository
}

func NewOrderService(
	transactor repos.Transactor,
	orderRepo repos.OrderRepository,
	menuItemRepo repos.MenuItemRepository,
	modifierOptionRepo repos.ModifierOptionRepository,
) OrderService {
	return &orderService{
		transactor:         transactor,
		OrderRepo:          orderRepo,
		MenuItemRepo:       menuItemRepo,
		ModifierOptionRepo: modifierOptionRepo,
	}
}

func (s *orderService) Create(ctx context.Context, input CreateOrderInput) (*dto.Order, error) {
	if len(input.OrderItems) == 0 {
		return nil, apperr.Invalid("order must contain at least one item")
	}

	uniqueItemIDs := ds.NewSet[uuid.UUID]()
	uniqueModifierIDs := ds.NewSet[uuid.UUID]()
	for _, item := range input.OrderItems {
		uniqueItemIDs.Add(item.MenuItemID)
		for _, mod := range item.ModifierOptions {
			uniqueModifierIDs.Add(mod.ModifierOptionID)
		}
	}

	menuItemsFromDB, err := s.MenuItemRepo.GetByIDsStrict(ctx, *uniqueItemIDs, repos.WithModifiers())
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			return nil, apperr.Invalid("one or more menu items do not exist")
		}
		return nil, fmt.Errorf("failed to get menu items: %w", err)
	}

	modifierOptionsFromDB, err := s.ModifierOptionRepo.GetByIDsStrict(ctx, *uniqueModifierIDs)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			return nil, apperr.Invalid("one or more modifier options do not exist")
		}
		return nil, fmt.Errorf("failed to get modifier options: %w", err)
	}

	err = s.validateOrderItems(input.OrderItems, input.RestaurantID, menuItemsFromDB, modifierOptionsFromDB)
	if err != nil {
		return nil, err
	}

	var orderItems []repos.OrderItemData
	for _, item := range input.OrderItems {
		var modifiers []repos.ModifierItemData
		for _, m := range item.ModifierOptions {
			modifiers = append(modifiers, repos.ModifierItemData{
				ModifierOptionID: m.ModifierOptionID,
				Quantity:         m.Quantity,
				OptionName:       modifierOptionsFromDB[m.ModifierOptionID].Name,
				OptionPrice:      modifierOptionsFromDB[m.ModifierOptionID].Price,
			})
		}
		orderItems = append(orderItems, repos.OrderItemData{
			MenuItemID:          item.MenuItemID,
			Quantity:            item.Quantity,
			ItemName:            menuItemsFromDB[item.MenuItemID].Name,
			ItemPrice:           menuItemsFromDB[item.MenuItemID].Price,
			SpecialInstructions: item.SpecialInstruction,
			ModifierOptions:     modifiers,
		})
	}
	data := &repos.CreateOrderData{
		OrderType:     input.OrderType,
		OrderStatus:   dto.OrderStatusOPEN,
		PaymentStatus: dto.PaymentStatusUNPAID,
		RestaurantID:  input.RestaurantID,
		OrderItems:    orderItems,
	}
	return repos.WithinTxResult(ctx, s.transactor, func(ctx context.Context) (*dto.Order, error) {
		return s.OrderRepo.Create(ctx, data)
	})
}

func (s *orderService) GetByID(ctx context.Context, id uuid.UUID) (*dto.Order, error) {
	return s.OrderRepo.GetByID(ctx, id, repos.WithOrderItems(repos.WithOrderItemModifierOptions()))
}

func (s *orderService) GetAllByRestaurant(ctx context.Context, restaurantID uuid.UUID) ([]*dto.Order, error) {
	return s.OrderRepo.GetAllByRestaurant(ctx, restaurantID)
}

func (s *orderService) Update(ctx context.Context, id uuid.UUID, req *dto.UpdateOrderRequest) (*dto.Order, error) {
	return s.OrderRepo.Update(ctx, &dto.UpdateOrderData{
		Request: req,
		ID:      id,
	})
}

func (s *orderService) Delete(ctx context.Context, id uuid.UUID) error {
	return s.OrderRepo.Delete(ctx, id)
}

func (s *orderService) validateOrderItems(
	items []OrderItemInput,
	restaurantID uuid.UUID,
	menuItemsFromDB map[uuid.UUID]*dto.MenuItem,
	modifierOptionsFromDB map[uuid.UUID]*dto.ModifierOption,
) error {
	for _, item := range items {
		menuItem, exists := menuItemsFromDB[item.MenuItemID]
		if !exists {
			return apperr.Invalid("menu item with ID %s does not exist", item.MenuItemID)
		}
		if menuItem.RestaurantID != restaurantID {
			return apperr.Invalid("menu item with ID %s does not belong to restaurant %s", item.MenuItemID, restaurantID)
		}
		if !menuItem.IsAvailable {
			return apperr.Invalid("menu item with ID %s is not available", item.MenuItemID)
		}
		if menuItem.Modifiers == nil {
			return fmt.Errorf("INTERNAL ERROR: menu item with ID %s has no modifiers loaded", item.MenuItemID)
		}

		ModifiersIds := ds.NewSet[uuid.UUID]()
		for _, mod := range menuItem.Modifiers {
			ModifiersIds.Add(mod.ID)
		}

		selectedPerModifier := make(map[uuid.UUID]int)
		selectedOptions := ds.NewSet[uuid.UUID]()
		for _, modOpt := range item.ModifierOptions {
			if selectedOptions.Contains(modOpt.ModifierOptionID) {
				return apperr.Invalid("modifier option with ID %s is listed more than once; use quantity instead", modOpt.ModifierOptionID)
			}
			selectedOptions.Add(modOpt.ModifierOptionID)

			modifierOption, exists := modifierOptionsFromDB[modOpt.ModifierOptionID]
			if !exists {
				return apperr.Invalid("modifier option with ID %s does not exist", modOpt.ModifierOptionID)
			}
			if !modifierOption.Available {
				return apperr.Invalid("modifier option with ID %s is not available", modOpt.ModifierOptionID)
			}
			if modOpt.Quantity < 1 {
				return apperr.Invalid("modifier option with ID %s has invalid quantity %d", modOpt.ModifierOptionID, modOpt.Quantity)
			}
			if !ModifiersIds.Contains(modifierOption.ModifierID) {
				return apperr.Invalid("modifier option with ID %s does not belong to menu item with ID %s", modOpt.ModifierOptionID, item.MenuItemID)
			}
			if modOpt.Quantity > modifierOption.MaxQuantity {
				return apperr.Invalid("modifier option with ID %s allows a quantity of at most %d", modOpt.ModifierOptionID, modifierOption.MaxQuantity)
			}
			selectedPerModifier[modifierOption.ModifierID]++
		}

		for _, mod := range menuItem.Modifiers {
			selected := selectedPerModifier[mod.ID]
			if selected < mod.MinSelect || selected > mod.MaxSelect {
				return apperr.Invalid("modifier with ID %s needs between %d and %d different options, got %d",
					mod.ID, mod.MinSelect, mod.MaxSelect, selected)
			}
		}
	}

	return nil
}
