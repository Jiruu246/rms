package server

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Jiruu246/rms/internal/config"
	"github.com/Jiruu246/rms/internal/cookies"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/handler"
	"github.com/Jiruu246/rms/internal/repos"
	"github.com/Jiruu246/rms/internal/services"
	"github.com/Jiruu246/rms/pkg/storage"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

type Middlewares struct {
	RestrictiveCORS func(origins []string) gin.HandlerFunc
	JWTMiddleware   func(secretKey []byte) gin.HandlerFunc
}
type Server struct {
	cfg             *config.Config
	client          *ent.Client
	engine          *gin.Engine
	srv             *http.Server
	middlewares     Middlewares
	cookieFactory   *cookies.Factory
	storageProvider storage.StorageProvider
}

func New(cfg *config.Config, client *ent.Client, storageProvider storage.StorageProvider, middlewares Middlewares) *Server {
	if cfg.Env == config.EnvProd {
		gin.SetMode(gin.ReleaseMode)
	}

	cookieFactory := cookies.NewFactory(cfg.Cookie)

	engine := gin.New()
	engine.Use(gin.Recovery())
	engine.Use(gin.Logger())

	engine.Use(middlewares.RestrictiveCORS(cfg.Server.AllowedOrigins))

	s := &Server{
		cfg:             cfg,
		client:          client,
		engine:          engine,
		middlewares:     middlewares,
		cookieFactory:   cookieFactory,
		storageProvider: storageProvider,
	}

	s.routes()

	s.srv = &http.Server{
		Addr:         fmt.Sprintf(":"+"%d", cfg.Server.Port),
		Handler:      engine,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}
	return s
}

func (s *Server) routes() {
	if s.cfg.Env != config.EnvProd {
		s.engine.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	healthHandler := handler.NewHealthHandler()
	s.engine.GET("/health", healthHandler.Health)

	// initialize repositories
	transactor := repos.NewEntTransactor(s.client)
	categoryRepo := repos.NewEntCategoryRepository(s.client)
	userRepo := repos.NewEntUserRepository(s.client)
	refreshTokenRepo := repos.NewEntRefreshTokenRepository(s.client)
	restaurantRepo := repos.NewEntRestaurantRepository(s.client, s.cfg.R2.PublicBaseURL)
	menuitemRepo := repos.NewEntMenuItemRepository(s.client, s.cfg.R2.PublicBaseURL)
	modifierRepo := repos.NewEntModifierRepository(s.client)
	modifierOptionRepo := repos.NewEntModifierOptionRepository(s.client)
	orderRepo := repos.NewEntOrderRepository(s.client)
	areaRepo := repos.NewEntAreaRepository(s.client)
	tableRepo := repos.NewEntTableRepository(s.client)
	mediaUploadRepo := repos.NewEntMediaUploadRepository(s.client)
	mediaAssetRepo := repos.NewEntMediaAssetRepository(s.client)

	// initialize services
	mediaService := services.NewMediaService(transactor, mediaUploadRepo, mediaAssetRepo, s.storageProvider, s.cfg.R2.UploadGrantExpiry)
	restaurantService := services.NewRestaurantService(transactor, restaurantRepo, mediaService)
	categoryService := services.NewCategoryService(categoryRepo, restaurantService)
	authService := services.NewAuthService(s.cfg.Auth, userRepo, refreshTokenRepo)
	userService := services.NewUserService(userRepo)
	menuItemService := services.NewMenuItemService(menuitemRepo, categoryRepo, modifierRepo, restaurantService, mediaService)
	modifierService := services.NewModifierService(transactor, modifierRepo, modifierOptionRepo, restaurantService)
	orderService := services.NewOrderService(transactor, orderRepo, menuitemRepo, modifierOptionRepo)
	areaService := services.NewAreaService(transactor, areaRepo, restaurantService)
	tableService := services.NewTableService(transactor, tableRepo, areaRepo, restaurantService)

	// initialize handlers
	categoryHandler := handler.NewCategoryHandler(categoryService)
	authHandler := handler.NewAuthHandler(s.cookieFactory, authService)
	userHandler := handler.NewUserHandler(userService)
	restaurantHandler := handler.NewRestaurantHandler(restaurantService)
	menuItemHandler := handler.NewMenuItemHandler(menuItemService)
	modifierHandler := handler.NewModifierHandler(modifierService)
	orderHandler := handler.NewOrderHandler(orderService)
	areaHandler := handler.NewAreaHandler(areaService)
	tableHandler := handler.NewTableHandler(tableService)

	JwtMiddleware := s.middlewares.JWTMiddleware(s.cfg.Auth.JwtSecret)

	api := s.engine.Group("/api")
	{
		//TODO: Not a great pattern, refactor later
		public := api.Group("/public")
		{
			public.POST("/order", orderHandler.CreateOrderPub)
		}

		auth := api.Group("/auth")
		{
			auth.POST("/register", authHandler.Register)
			auth.POST("/login", authHandler.Login)
			auth.POST("/refresh", authHandler.Refresh)
			auth.POST("/logout", authHandler.Logout)
		}

		categories := api.Group("/categories")
		{
			// Apply JWT middleware to all category routes
			categories.Use(JwtMiddleware)

			categories.POST("", categoryHandler.CreateCategory)
			categories.GET("", categoryHandler.GetCategories)
			categories.GET("/:id", categoryHandler.GetCategory)
			categories.PATCH("/:id", categoryHandler.UpdateCategory)
			categories.DELETE("/:id", categoryHandler.DeleteCategory)
		}

		users := api.Group("/users")
		users.Use(JwtMiddleware)
		{
			users.GET("/profile", userHandler.GetProfile)
			users.PATCH("/profile", userHandler.UpdateProfile)
		}

		restaurants := api.Group("/restaurants")
		{
			// Apply JWT middleware to all restaurant routes
			restaurants.Use(JwtMiddleware)

			restaurants.POST("", restaurantHandler.CreateRestaurant)
			restaurants.GET("", restaurantHandler.GetRestaurants)
			restaurants.GET("/:id", restaurantHandler.GetRestaurant)
			restaurants.PATCH("/:id", restaurantHandler.UpdateRestaurant)
			restaurants.POST("/:id/images/:slot/uploads", restaurantHandler.CreateRestaurantImageUpload)
			restaurants.PUT("/:id/images/:slot", restaurantHandler.UpdateRestaurantImage)
			restaurants.DELETE("/:id/images/:slot", restaurantHandler.DeleteRestaurantImage)
		}

		menuItems := api.Group("/menu-items")
		{
			// Apply JWT middleware to all menu item routes
			menuItems.Use(JwtMiddleware)

			menuItems.POST("", menuItemHandler.CreateMenuItem)
			menuItems.GET("", menuItemHandler.GetMenuItems)
			menuItems.GET("/:id", menuItemHandler.GetMenuItem)
			menuItems.PATCH("/:id", menuItemHandler.UpdateMenuItem)
			menuItems.DELETE("/:id", menuItemHandler.DeleteMenuItem)
			menuItems.POST("/:id/images/:slot/uploads", menuItemHandler.CreateMenuItemImageUpload)
			menuItems.PUT("/:id/images/:slot", menuItemHandler.UpdateMenuItemImage)
			menuItems.DELETE("/:id/images/:slot", menuItemHandler.DeleteMenuItemImage)
			menuItems.PUT("/:id/modifiers/:modifier_id", menuItemHandler.AttachMenuItemModifier)
			menuItems.DELETE("/:id/modifiers/:modifier_id", menuItemHandler.DetachMenuItemModifier)
		}

		modifiers := api.Group("/modifiers")
		{
			// Apply JWT middleware to all modifier routes
			modifiers.Use(JwtMiddleware)

			modifiers.POST("", modifierHandler.CreateModifier)
			modifiers.GET("", modifierHandler.GetAllModifiers)
			modifiers.GET(":id", modifierHandler.GetModifier)
			modifiers.PATCH(":id", modifierHandler.UpdateModifier)
			modifiers.DELETE(":id", modifierHandler.DeleteModifier)
		}

		orders := api.Group("/orders")
		{
			orders.Use(JwtMiddleware)

			orders.POST("", orderHandler.CreateOrderPub)
			orders.GET("/:id", orderHandler.GetOrder)
			orders.GET("", orderHandler.GetOrders)
			orders.PATCH("/:id", orderHandler.UpdateOrder)
			orders.DELETE("/:id", orderHandler.DeleteOrder)
		}

		areas := api.Group("/areas")
		{
			areas.Use(JwtMiddleware)

			areas.POST("", areaHandler.CreateArea)
			areas.GET("", areaHandler.GetAreas)
			areas.GET("/:id", areaHandler.GetArea)
			areas.PATCH("/:id", areaHandler.UpdateArea)
			areas.DELETE("/:id", areaHandler.DeleteArea)
		}

		tables := api.Group("/tables")
		{
			tables.Use(JwtMiddleware)

			tables.POST("", tableHandler.CreateTable)
			tables.GET("", tableHandler.GetTables)
			tables.GET("/:id", tableHandler.GetTable)
			tables.PATCH("/:id", tableHandler.UpdateTable)
			tables.DELETE("/:id", tableHandler.DeleteTable)
		}
	}
}

// Start runs the HTTP server.
func (s *Server) Start() error {
	fmt.Printf("listening on %s\n", s.srv.Addr)
	return s.srv.ListenAndServe()
}

// Shutdown gracefully stops the server, letting in-flight requests finish
// until ctx is done. The caller sets the deadline (server.shutdown_timeout).
func (s *Server) Shutdown(ctx context.Context) error {
	return s.srv.Shutdown(ctx)
}

// Engine returns the gin engine for testing purposes
func (s *Server) Engine() *gin.Engine {
	return s.engine
}
