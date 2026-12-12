module github.com/jamesadewara/atunse-contracts/testdata/consumer-go

go 1.27.0

require github.com/jamesadewara/atunse-contracts/gen/go v0.0.0

require google.golang.org/protobuf v1.36.12 // indirect

replace github.com/jamesadewara/atunse-contracts/gen/go => ../../../gen/go
