// Package internalgrpc — gRPC-сервер
package internalgrpc

//go:generate protoc --proto_path=../../../api --go_out=../../../ --go_opt=module=github.com/varexsk/anti-bruteforce --go-grpc_out=../../../ --go-grpc_opt=module=github.com/varexsk/anti-bruteforce ../../../api/antibruteforce/v1/antibruteforce.proto
