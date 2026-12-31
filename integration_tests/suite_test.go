package integration_tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http/httptest"
	"net/url"
	"os"
	"time"

	"github.com/Jiruu246/rms/internal/config"
	"github.com/Jiruu246/rms/internal/ent"
	"github.com/Jiruu246/rms/internal/server"
	"github.com/Jiruu246/rms/pkg/database"
	"github.com/Jiruu246/rms/pkg/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
)

// IntegrationTestSuite defines the test suite structure
type IntegrationTestSuite struct {
	suite.Suite
	cfg        *config.Config
	client     *ent.Client
	adminConn  *pgx.Conn
	testDBName string
}

func DefaultMiddleware() server.Middlewares {
	return server.Middlewares{
		RestrictiveCORS: func(origins []string) gin.HandlerFunc {
			return func(c *gin.Context) {
				c.Next()
			}
		},
		JWTMiddleware: func(secretKey []byte) gin.HandlerFunc {
			return func(c *gin.Context) {
				c.Next()
			}
		},
	}
}

// SetupSuite runs once before the entire test suite
func (s *IntegrationTestSuite) SetupSuite() {
	ctx := context.Background()
	if err := godotenv.Load(".env.test"); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			log.Printf(".env.test not found; using existing environment variables")
		} else {
			s.Require().NoError(err, "Failed to load .env.test")
		}
	}
	// TODO: find a way to fix the directory issue so we can use Load() instead of LoadTestConfig()
	cfg, err := config.LoadTestConfig()
	s.Require().NoError(err, "Failed to load config")
	s.cfg = cfg

	// Create test database
	client, err := s.createTestDatabase(ctx, cfg)
	s.Require().NoError(err, "Failed to create test database")
	s.client = client

	// Run migrations on test database
	err = s.runMigrations(ctx)
	s.Require().NoError(err, "Failed to run migrations")

	log.Printf("Integration test suite setup completed with database: %s", s.testDBName)
}

// TearDownSuite runs once after the entire test suite
func (s *IntegrationTestSuite) TearDownSuite() {
	ctx := context.Background()

	// Close client connection
	if s.client != nil {
		err := s.client.Close()
		if err != nil {
			log.Printf("Failed to close database client: %v", err)
		}
	}

	// Drop test database
	err := s.dropTestDatabase(ctx)
	if err != nil {
		log.Printf("Failed to drop test database: %v", err)
	}

	// Close admin connection
	if s.adminConn != nil {
		err := s.adminConn.Close(ctx)
		if err != nil {
			log.Printf("Failed to close admin connection: %v", err)
		}
	}

	log.Printf("Integration test suite cleanup completed")
}

func (s *IntegrationTestSuite) CreateServerWithMiddleware(middlewares server.Middlewares) *server.Server {
	return server.New(s.cfg, s.client, newFakeStorageProvider(), middlewares)
}

func (s *IntegrationTestSuite) CreateServer() *server.Server {
	return s.CreateServerWithMiddleware(DefaultMiddleware())
}

func (s *IntegrationTestSuite) TearDownTest() {
	s.cleanupTestData()
}

// createTestDatabase creates a new database for testing
func (s *IntegrationTestSuite) createTestDatabase(ctx context.Context, cfg *config.Config) (*ent.Client, error) {
	// Connect to PostgreSQL server (not to a specific database)
	conn, err := pgx.Connect(ctx, cfg.Database.URL)
	if err != nil {
		log.Printf("Failed to connect to PostgreSQL server: %v", err)
		return nil, err
	}
	s.adminConn = conn

	s.testDBName = fmt.Sprintf("rms_test_%d", time.Now().Unix())

	// Create test database
	createDBQuery := fmt.Sprintf(`CREATE DATABASE "%s"`, s.testDBName)
	_, err = conn.Exec(ctx, createDBQuery)
	if err != nil {
		log.Printf("Failed to create test database: %v", err)
		return nil, err
	}

	// Same server and credentials as the admin connection, different database.
	dsnURL, err := url.Parse(cfg.Database.URL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	dsnURL.Path = "/" + s.testDBName

	client, err := database.NewEntClient(dsnURL.String())
	if err != nil {
		log.Printf("Failed to create Ent client: %v", err)
		return nil, err
	}

	return client, nil
}

// dropTestDatabase drops the test database
func (s *IntegrationTestSuite) dropTestDatabase(ctx context.Context) error {
	if s.adminConn == nil {
		return nil
	}

	// Terminate any active connections to the test database
	terminateQuery := `
		SELECT pg_terminate_backend(pid)
		FROM pg_stat_activity
		WHERE datname = $1 AND pid <> pg_backend_pid()
	`
	_, err := s.adminConn.Exec(ctx, terminateQuery, s.testDBName)
	if err != nil {
		log.Printf("Warning: failed to terminate connections to test database: %v", err)
	}

	// Drop test database
	dropDBQuery := fmt.Sprintf(`DROP DATABASE IF EXISTS "%s"`, s.testDBName)
	_, err = s.adminConn.Exec(ctx, dropDBQuery)
	if err != nil {
		return fmt.Errorf("failed to drop test database: %w", err)
	}

	return nil
}

// runMigrations applies database migrations to the test database
func (s *IntegrationTestSuite) runMigrations(ctx context.Context) error {
	return s.client.Schema.Create(ctx)
}

// cleanupTestData removes all data from test database between tests
func (s *IntegrationTestSuite) cleanupTestData() {
	ctx := context.Background()

	// Delete data from all Ent entities
	// Add more entities as your schema grows

	// Delete all categories
	_, err := s.client.Category.Delete().Exec(ctx)
	if err != nil {
		log.Printf("Warning: failed to delete categories: %v", err)
	}

	// media_assets references media_uploads via upload_id — delete children first.
	_, err = s.client.MediaAsset.Delete().Exec(ctx)
	if err != nil {
		log.Printf("Warning: failed to delete media assets: %v", err)
	}
	_, err = s.client.MediaUpload.Delete().Exec(ctx)
	if err != nil {
		log.Printf("Warning: failed to delete media uploads: %v", err)
	}
}

// request calls the API as userID. A string body is sent as raw JSON.
func (s *IntegrationTestSuite) request(userID uuid.UUID, method, url string, body any) *httptest.ResponseRecorder {
	var payload []byte
	switch b := body.(type) {
	case nil:
	case string:
		payload = []byte(b)
	default:
		var err error
		payload, err = json.Marshal(b)
		s.Require().NoError(err)
	}

	req := httptest.NewRequest(method, url, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.CreateServerWithMiddleware(middlewareForUser(userID)).Engine().ServeHTTP(w, req)
	return w
}

func decodeData[T any](s interface{ Require() *require.Assertions }, w *httptest.ResponseRecorder) T {
	var response utils.APIResponse[T]
	s.Require().NoError(json.Unmarshal(w.Body.Bytes(), &response), w.Body.String())
	return response.Data
}

func (s *IntegrationTestSuite) setupRestaurant() *ent.Restaurant {
	restaurant, err := SetupRestaurant(s.client, s.T().Context())
	s.Require().NoError(err)
	return restaurant
}
