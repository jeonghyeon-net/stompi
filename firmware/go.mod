module github.com/jeonghyeon-net/stompi/firmware

go 1.27.5

tool (
	connectrpc.com/connect/v2/cmd/protoc-gen-connect-go
	github.com/jeonghyeon-net/go-raspi5/cmd/raspi5
	google.golang.org/protobuf/cmd/protoc-gen-go
)

require (
	connectrpc.com/connect/v2 v2.2.0
	github.com/jeonghyeon-net/go-raspi5 v0.0.0-20261223080027-e289814ad57b
	golang.org/x/crypto/x509roots/fallback v0.0.0-20261216131220-24b868333c62
	google.golang.org/protobuf v1.36.12
)

require (
	github.com/coder/websocket v1.8.15 // indirect
	github.com/google/btree v1.1.2 // indirect
	github.com/soypat/lneto v0.4.0 // indirect
	github.com/usbarmory/go-net v0.0.0-20261214131125-ec57ac5b2ddb // indirect
	github.com/usbarmory/tamago v1.27.5 // indirect
	golang.org/x/exp v0.0.0-20260727155853-b88d891fe743 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	gvisor.dev/gvisor v0.0.0-20261123062844-83df8eae069e // indirect
	tinygo.org/x/bluetooth v0.17.1-0.20261218170406-2c457eb2a326 // indirect
)
