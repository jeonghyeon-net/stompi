//go:build tamago

package service

import (
	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Answer passes the text of an error on to the phone.
func Answer(err error) (*emptypb.Empty, error) {
	if err != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, err.Error())
	}
	return &emptypb.Empty{}, nil
}
