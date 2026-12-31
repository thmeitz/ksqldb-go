package ksqldb_test

import (
	"bytes"
	"context"
	"io"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/thmeitz/ksqldb-go"
	mocknet "github.com/thmeitz/ksqldb-go/mocks/net"
	"github.com/thmeitz/ksqldb-go/net"
)

func TestHandleGetRequest_StatusCodeError(t *testing.T) {
	ctx := context.Background()
	fn := ksqldb.HandleGetRequest
	r := ioutil.NopCloser(bytes.NewReader([]byte("")))
	res := http.Response{StatusCode: 400, Body: r}

	m := &mocknet.HTTPClient{}
	m.On("Get", ctx, mock.Anything).Return(&res, nil)

	_, err := fn(ctx, m, "/bla")

	require.NotNil(t, err)
}

func TestHandleRequestError(t *testing.T) {
}

func TestNewKsqlRequest(t *testing.T) {
	ctx := context.Background()
	postFn := ksqldb.NewKsqlRequest
	client, _ := net.NewHTTPClient(net.Options{}, nil)
	r := ioutil.NopCloser(bytes.NewReader([]byte("hallo")))
	req, err := postFn(ctx, &client, r)
	require.NotNil(t, req)
	require.Nil(t, err)
	require.Equal(t, "/ksql", req.URL.Path)
}

func TestNewPostRequest_Error(t *testing.T) {
	postFn := ksqldb.NewPostRequest

	client, _ := net.NewHTTPClient(net.Options{}, nil)
	r := ioutil.NopCloser(bytes.NewReader([]byte("hallo")))
	req, err := postFn(&client, nil, "/bla", r)
	require.Nil(t, req)
	require.NotNil(t, err)
	require.Equal(t, "can't create new request with context: net/http: nil Context", err.Error())
}

func TestNewPostRequest_Successful(t *testing.T) {
	postFn := ksqldb.NewPostRequest

	client, _ := net.NewHTTPClient(net.Options{}, nil)
	r := ioutil.NopCloser(bytes.NewReader([]byte("hallo")))
	req, err := postFn(&client, context.TODO(), "/bla", r)
	require.NotNil(t, req)
	require.Nil(t, err)
}

func TestRequestMediaTypes(t *testing.T) {
	const (
		ksqlJSON  = "application/vnd.ksql.v1+json"
		plainJSON = "application/json"
		delimited = "application/vnd.ksqlapi.delimited.v1"
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contentType := r.Header.Values("Content-Type")
		accept := r.Header.Values("Accept")
		switch r.URL.Path {
		case "/info":
			assert.Empty(t, contentType)
			assert.Equal(t, []string{ksqlJSON}, accept)
			io.WriteString(w, "{}")
		case "/ksql", "/ksql/terminate":
			assert.Equal(t, []string{ksqlJSON}, contentType)
			assert.Equal(t, []string{ksqlJSON}, accept)
			io.WriteString(w, "[]")
		case "/close-query":
			assert.Equal(t, []string{plainJSON}, contentType)
			assert.Equal(t, []string{plainJSON}, accept)
		case "/query-stream":
			assert.Equal(t, []string{plainJSON}, contentType)
			assert.Len(t, accept, 1)
			switch r.Header.Get("Accept") {
			case plainJSON:
				io.WriteString(w, `[{"columnNames":["N"],"columnTypes":["INTEGER"]},[42]]`)
			case delimited:
				io.WriteString(w, "{\"queryId\":\"q\"}\n[42]\n")
			default:
				t.Errorf("unexpected query Accept header: %v", accept)
				w.WriteHeader(http.StatusNotAcceptable)
			}
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client, err := ksqldb.NewClientWithOptions(net.Options{BaseUrl: server.URL})
	require.NoError(t, err)
	defer client.Close()
	ctx := context.Background()
	_, err = client.GetServerInfo(ctx)
	require.NoError(t, err)
	_, err = client.Execute(ctx, ksqldb.ExecOptions{KSql: "SHOW STREAMS;"})
	require.NoError(t, err)
	_, err = client.TerminateCluster(ctx)
	require.NoError(t, err)
	require.NoError(t, client.ClosePushQuery(ctx, "q"))

	query := ksqldb.QueryOptions{Sql: "SELECT * FROM items;"}
	header, data, err := client.Pull(ctx, query)
	require.NoError(t, err)
	require.Len(t, header.Columns, 1)
	require.Equal(t, ksqldb.Payload{{float64(42)}}, data)

	rows := make(chan ksqldb.Row, 1)
	headers := make(chan ksqldb.Header, 1)
	require.NoError(t, client.Push(ctx, query, rows, headers))
	require.Len(t, headers, 1)
	require.Equal(t, "q", (<-headers).QueryId)
	require.Len(t, rows, 1)
	require.Equal(t, ksqldb.Row{float64(42)}, <-rows)
}

func TestNewQueryStreamRequest(t *testing.T) {
	postFn := ksqldb.NewQueryStreamRequest
	client, _ := net.NewHTTPClient(net.Options{}, nil)
	r := ioutil.NopCloser(bytes.NewReader([]byte("hallo")))
	req, err := postFn(&client, context.TODO(), r)
	require.NotNil(t, req)
	require.Nil(t, err)
	require.Equal(t, "localhost:8088", req.Host)
	require.Equal(t, "POST", req.Method)
	require.Equal(t, "/query-stream", req.URL.Path)
}
