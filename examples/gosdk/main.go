// Copyright 2025 Redpanda Data, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package main demonstrates serving a generated gRPC-to-MCP binding over
// stdio with the official modelcontextprotocol/go-sdk.
package main

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	testdata "github.com/sgg/protoc-gen-go-mcp/pkg/testdata/gen/go/testdata"
	"github.com/sgg/protoc-gen-go-mcp/pkg/testdata/gen/go/testdata/testdatamcp"
)

func main() {
	s := mcp.NewServer(&mcp.Implementation{
		Name:    "Example gRPC-MCP server",
		Version: "1.0.0",
	}, nil)

	testdatamcp.RegisterTestServiceHandler(s, &testServer{})

	fmt.Println("Serving over stdio with modelcontextprotocol/go-sdk")
	if err := s.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fmt.Printf("Server error: %v\n", err)
	}
}

type testServer struct{}

func (t *testServer) CreateItem(_ context.Context, in *testdata.CreateItemRequest) (*testdata.CreateItemResponse, error) {
	return &testdata.CreateItemResponse{Id: "item-123"}, nil
}

func (t *testServer) GetItem(_ context.Context, in *testdata.GetItemRequest) (*testdata.GetItemResponse, error) {
	return &testdata.GetItemResponse{
		Item: &testdata.Item{Id: in.GetId(), Name: "Retrieved item"},
	}, nil
}

func (t *testServer) ProcessWellKnownTypes(_ context.Context, _ *testdata.ProcessWellKnownTypesRequest) (*testdata.ProcessWellKnownTypesResponse, error) {
	return &testdata.ProcessWellKnownTypesResponse{Message: "Processed well-known types"}, nil
}

func (t *testServer) TestValidation(_ context.Context, _ *testdata.TestValidationRequest) (*testdata.TestValidationResponse, error) {
	return &testdata.TestValidationResponse{Success: true, Message: "Validation test completed"}, nil
}
