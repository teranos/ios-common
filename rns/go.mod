module github.com/teranos/ios-common/rns

go 1.26.0

require (
	connectrpc.com/connect/v2 v2.2.0
	google.golang.org/protobuf v1.36.11
)

tool (
	connectrpc.com/connect/v2/cmd/protoc-gen-connect-go
	google.golang.org/protobuf/cmd/protoc-gen-go
)
