package databases

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/RedisLabs/rediscloud-go-api/internal"
	"github.com/RedisLabs/rediscloud-go-api/redis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestCreateDatabase_shardingType(t *testing.T) {
	testCases := []struct {
		name         string
		request      CreateDatabase
		expectedJSON string
	}{
		{
			name:         "unset sharding type is omitted",
			request:      CreateDatabase{},
			expectedJSON: `{}`,
		},
		{
			name: "default regex rules",
			request: CreateDatabase{
				ShardingType: redis.String(ShardingTypeDefaultRegexRules),
			},
			expectedJSON: `{"shardingType":"default-regex-rules"}`,
		},
		{
			name: "custom regex rules",
			request: CreateDatabase{
				ShardingType: redis.String(ShardingTypeCustomRegexRules),
			},
			expectedJSON: `{"shardingType":"custom-regex-rules"}`,
		},
		{
			name: "redis OSS hashing",
			request: CreateDatabase{
				ShardingType: redis.String(ShardingTypeRedisOSSHashing),
			},
			expectedJSON: `{"shardingType":"redis-oss-hashing"}`,
		},
		{
			name: "existing creation fields with sharding type",
			request: CreateDatabase{
				Name:            redis.String("example"),
				Protocol:        redis.String("redis"),
				MemoryLimitInGB: redis.Float64(2.5),
				ShardingType:    redis.String(ShardingTypeCustomRegexRules),
				Replication:     redis.Bool(false),
				ThroughputMeasurement: &CreateThroughputMeasurement{
					By:    redis.String("operations-per-second"),
					Value: redis.Int(2000),
				},
				SourceIP: []*string{redis.String("192.0.2.0/24")},
			},
			expectedJSON: `{
				"name":"example",
				"protocol":"redis",
				"memoryLimitInGb":2.5,
				"shardingType":"custom-regex-rules",
				"replication":false,
				"throughputMeasurement":{"by":"operations-per-second","value":2000},
				"sourceIp":["192.0.2.0/24"]
			}`,
		},
	}

	for _, test := range testCases {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/subscriptions/123/databases":
					assert.Equal(t, http.MethodPost, r.Method)
					body, err := io.ReadAll(r.Body)
					if !assert.NoError(t, err) {
						http.Error(w, "failed to read request", http.StatusBadRequest)
						return
					}
					assert.JSONEq(t, test.expectedJSON, string(body))
					_, err = io.WriteString(w, `{"taskId":"task-1"}`)
					assert.NoError(t, err)
				case "/tasks/task-1":
					assert.Equal(t, http.MethodGet, r.Method)
					_, err := io.WriteString(w, `{"status":"processing-completed","response":{"resourceId":456}}`)
					assert.NoError(t, err)
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			logger := log.New(io.Discard, "", 0)
			client, err := internal.NewHttpClient(server.Client(), server.URL, logger)
			require.NoError(t, err)
			api := NewAPI(client, internal.NewAPI(client, logger), logger)

			id, err := api.Create(context.Background(), 123, test.request)
			require.NoError(t, err)
			assert.Equal(t, 456, id)
		})
	}
}

func TestListDatabase_stopsOn404(t *testing.T) {
	client := &mockHttpClient{}
	subject := newListDatabase(context.TODO(), client, 5, 100)

	client.On("GetWithQuery", context.TODO(), "list databases for 5", "/subscriptions/5/databases", url.Values{"limit": {"100"}, "offset": {"0"}}, mock.AnythingOfType("*databases.listDatabaseResponse")).Run(func(args mock.Arguments) {
		response := args.Get(4).(*listDatabaseResponse)
		response.Subscription = []*listDbSubscription{
			{
				ID: redis.Int(5),
				Databases: []*Database{
					{
						ID: redis.Int(1),
					},
					{
						ID: redis.Int(2),
					},
				},
			},
		}
	}).Return(nil)

	assert.True(t, subject.Next())
	assert.NoError(t, subject.Err())
	assert.Equal(t, &Database{
		ID: redis.Int(1),
	}, subject.Value())
	assert.True(t, subject.Next())
	assert.NoError(t, subject.Err())
	assert.Equal(t, &Database{
		ID: redis.Int(2),
	}, subject.Value())

	client.On("GetWithQuery", context.TODO(), "list databases for 5", "/subscriptions/5/databases", url.Values{"limit": {"100"}, "offset": {"100"}}, mock.AnythingOfType("*databases.listDatabaseResponse")).Run(func(args mock.Arguments) {
		response := args.Get(4).(*listDatabaseResponse)
		response.Subscription = []*listDbSubscription{
			{
				ID: redis.Int(5),
				Databases: []*Database{
					{
						ID: redis.Int(3),
					},
				},
			},
		}
	}).Return(nil)

	assert.True(t, subject.Next())
	assert.NoError(t, subject.Err())
	assert.Equal(t, &Database{
		ID: redis.Int(3),
	}, subject.Value())

	client.On("GetWithQuery", context.TODO(), "list databases for 5", "/subscriptions/5/databases", url.Values{"limit": {"100"}, "offset": {"200"}}, mock.AnythingOfType("*databases.listDatabaseResponse")).
		Return(&internal.HTTPError{StatusCode: 404})

	assert.False(t, subject.Next())
	assert.NoError(t, subject.Err())
	assert.Nil(t, subject.Value())
}

func TestListDatabase_recordsError(t *testing.T) {
	client := &mockHttpClient{}

	expected := fmt.Errorf("stop")
	client.On("GetWithQuery", context.TODO(), "list databases for 5", "/subscriptions/5/databases", url.Values{"limit": {"1"}, "offset": {"0"}}, mock.AnythingOfType("*databases.listDatabaseResponse")).
		Return(expected)

	subject := newListDatabase(context.TODO(), client, 5, 1)
	assert.False(t, subject.Next())
	assert.Equal(t, expected, subject.Err())
	assert.Nil(t, subject.Value())
}

func TestGetCertificate_success(t *testing.T) {
	client := &mockHttpClient{}
	api := NewAPI(client, nil, nil)

	expected := &DatabaseCertificate{
		PublicCertificatePEMString: "test-certificate",
	}

	client.On("Get", context.TODO(), "get TLS certificate for database 123 in subscription 456", "/subscriptions/456/databases/123/certificate", mock.AnythingOfType("*databases.DatabaseCertificate")).
		Run(func(args mock.Arguments) {
			cert := args.Get(3).(*DatabaseCertificate)
			cert.PublicCertificatePEMString = "test-certificate"
		}).Return(nil)

	result, err := api.GetCertificate(context.TODO(), 456, 123)
	assert.NoError(t, err)
	assert.Equal(t, expected, result)
}

func TestGetCertificate_error(t *testing.T) {
	client := &mockHttpClient{}
	api := NewAPI(client, nil, nil)

	expected := fmt.Errorf("test error")
	client.On("Get", context.TODO(), "get TLS certificate for database 123 in subscription 456", "/subscriptions/456/databases/123/certificate", mock.AnythingOfType("*databases.DatabaseCertificate")).
		Return(expected)

	result, err := api.GetCertificate(context.TODO(), 456, 123)
	assert.Error(t, err)
	assert.Equal(t, expected, err)
	assert.Nil(t, result)
}

type mockHttpClient struct {
	mock.Mock
}

func (m *mockHttpClient) Get(ctx context.Context, name, path string, responseBody interface{}) error {
	args := m.Called(ctx, name, path, responseBody)
	return args.Error(0)
}

func (m *mockHttpClient) GetWithQuery(ctx context.Context, name, path string, query url.Values, responseBody interface{}) error {
	args := m.Called(ctx, name, path, query, responseBody)
	return args.Error(0)
}

func (m *mockHttpClient) Post(ctx context.Context, name, path string, requestBody interface{}, responseBody interface{}) error {
	args := m.Called(ctx, name, path, requestBody, responseBody)
	return args.Error(0)
}

func (m *mockHttpClient) Put(ctx context.Context, name, path string, requestBody interface{}, responseBody interface{}) error {
	args := m.Called(ctx, name, path, requestBody, responseBody)
	return args.Error(0)
}

func (m *mockHttpClient) Delete(ctx context.Context, name, path string, requestBody interface{}, responseBody interface{}) error {
	args := m.Called(ctx, name, path, responseBody)
	return args.Error(0)
}
