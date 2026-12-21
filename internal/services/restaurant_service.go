package services

import (
	"context"

	"github.com/Jiruu246/rms/internal/authz"
	"github.com/Jiruu246/rms/internal/dto"
	"github.com/Jiruu246/rms/internal/ent/mediaupload"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/google/uuid"
)

const (
	ActionReadRestaurant   authz.Action = "restaurant:read"
	ActionUpdateRestaurant authz.Action = "restaurant:update"
	ActionDeleteRestaurant authz.Action = "restaurant:delete"
)

// restaurantImageSlotPurposes declares which upload purpose each restaurant
// image slot accepts. The shared flow lives in media_slots.go.
var restaurantImageSlotPurposes = map[dto.RestaurantImageSlot]mediaupload.Purpose{
	dto.RestaurantImageSlotLogo:  mediaupload.PurposeRestaurantLogo,
	dto.RestaurantImageSlotCover: mediaupload.PurposeRestaurantCoverImage,
}

type RestaurantService interface {
	Create(ctx context.Context, data *dto.CreateRestaurantData) (*dto.Restaurant, error)
	GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.Restaurant, error)
	GetAll(ctx context.Context, actor authz.Actor) ([]*dto.Restaurant, error)
	Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateRestaurantRequest) (*dto.Restaurant, error)
	// Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error
	CreateImageUpload(ctx context.Context, actor authz.Actor, id uuid.UUID, slot dto.RestaurantImageSlot, req *dto.CreateUploadRequest) (*dto.CreateUploadResult, error)
	UpdateImage(ctx context.Context, actor authz.Actor, id uuid.UUID, slot dto.RestaurantImageSlot, uploadID uuid.UUID) (*dto.Restaurant, error)
	ClearImage(ctx context.Context, actor authz.Actor, id uuid.UUID, slot dto.RestaurantImageSlot) (*dto.Restaurant, error)
	AuthorizeOwnership(ctx context.Context, actor authz.Actor, action authz.Action, restaurantID uuid.UUID) error
}

type restaurantService struct {
	restaurantRepo repos.RestaurantRepository
	images         mediaSlots[dto.RestaurantImageSlot, *dto.Restaurant]
	authorizer     authz.Authorizer
	transactor     repos.Transactor
}

func NewRestaurantService(transactor repos.Transactor, repo repos.RestaurantRepository, mediaService MediaService) RestaurantService {
	s := &restaurantService{
		restaurantRepo: repo,
		authorizer:     authz.NewPolicyAuthorizer(),
		transactor:     transactor,
	}
	s.images = mediaSlots[dto.RestaurantImageSlot, *dto.Restaurant]{
		media:    mediaService,
		purposes: restaurantImageSlotPurposes,
		authorize: func(ctx context.Context, actor authz.Actor, id uuid.UUID) error {
			return s.AuthorizeOwnership(ctx, actor, ActionUpdateRestaurant, id)
		},
		swap:   repo.SwapImage,
		reload: repo.GetByID,
	}
	return s
}

func (s *restaurantService) Create(ctx context.Context, data *dto.CreateRestaurantData) (*dto.Restaurant, error) {
	return s.restaurantRepo.Create(ctx, data)
}

func (s *restaurantService) GetByID(ctx context.Context, actor authz.Actor, id uuid.UUID) (*dto.Restaurant, error) {
	if err := s.AuthorizeOwnership(ctx, actor, ActionReadRestaurant, id); err != nil {
		return nil, err
	}
	return s.restaurantRepo.GetByID(ctx, id)
}

func (s *restaurantService) GetAll(ctx context.Context, actor authz.Actor) ([]*dto.Restaurant, error) {
	return s.restaurantRepo.GetAllForUser(ctx, actor.UserID)
}

func (s *restaurantService) Update(ctx context.Context, actor authz.Actor, id uuid.UUID, req *dto.UpdateRestaurantRequest) (*dto.Restaurant, error) {
	if err := s.AuthorizeOwnership(ctx, actor, ActionUpdateRestaurant, id); err != nil {
		return nil, err
	}

	return s.restaurantRepo.Update(ctx, &dto.UpdateRestaurantData{Request: req, ID: id})
}

func (s *restaurantService) CreateImageUpload(ctx context.Context, actor authz.Actor, id uuid.UUID, slot dto.RestaurantImageSlot, req *dto.CreateUploadRequest) (*dto.CreateUploadResult, error) {
	return s.images.CreateUpload(ctx, actor, id, slot, req)
}

func (s *restaurantService) UpdateImage(ctx context.Context, actor authz.Actor, id uuid.UUID, slot dto.RestaurantImageSlot, uploadID uuid.UUID) (*dto.Restaurant, error) {
	return s.images.Attach(ctx, actor, id, slot, uploadID)
}

func (s *restaurantService) ClearImage(ctx context.Context, actor authz.Actor, id uuid.UUID, slot dto.RestaurantImageSlot) (*dto.Restaurant, error) {
	return s.images.Clear(ctx, actor, id, slot)
}

// TODO: Need to think about resource cleaning when deleting a restaurant
// func (s *restaurantService) Delete(ctx context.Context, actor authz.Actor, id uuid.UUID) error {
// 	if err := s.AuthorizeOwnership(ctx, actor, ActionDeleteRestaurant, id); err != nil {
// 		return err
// 	}
// 	return s.restaurantRepo.Delete(ctx, id)
// }

func (s *restaurantService) AuthorizeOwnership(ctx context.Context, actor authz.Actor, action authz.Action, restaurantID uuid.UUID) error {
	resource, err := s.restaurantRepo.GetAuthorizationResource(ctx, restaurantID)
	if err != nil {
		return err
	}

	_, err = s.authorizer.Authorize(ctx, authz.Request{
		Actor:    actor,
		Action:   action,
		Resource: resource,
	})
	return err
}
