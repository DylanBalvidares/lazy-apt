package service

import (
	"context"
	"fmt"

	"lazy-apt/internal/domain"
)

type OperationAdapter interface {
	Arguments(domain.Operation, string) ([]string, error)
	Busy(context.Context) (bool, error)
}

type Operations struct{ adapter OperationAdapter }

func NewOperations(adapter OperationAdapter) *Operations { return &Operations{adapter: adapter} }

func (o *Operations) Prepare(ctx context.Context, op domain.Operation, name string) error {
	if op != domain.OpUpdate && name == "" {
		return fmt.Errorf("selecciona un paquete")
	}
	busy, err := o.adapter.Busy(ctx)
	if err != nil {
		return err
	}
	if busy {
		return fmt.Errorf("hay otra operación APT/dpkg en curso; inténtalo más tarde")
	}
	_, err = o.adapter.Arguments(op, name)
	return err
}
