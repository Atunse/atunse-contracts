module github.com/jamesadewara/atunse-contracts/fakes/go

go 1.27.0

require (
	connectrpc.com/connect/v2 v2.1.0
	github.com/jamesadewara/atunse-contracts/gen/go v0.0.0
	google.golang.org/protobuf v1.36.12
)

replace github.com/jamesadewara/atunse-contracts/gen/go => ../../gen/go
