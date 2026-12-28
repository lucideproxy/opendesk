//go:build windows

package comtest

import (
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lucideproxy/opendesk/host/internal/win32"
)

const (
	queryInterface = 0
	addReference   = 1
	release        = 2
	tableSize      = 256

	Succeeded       = 0
	NotImplemented  = 0x80004001
	unknownIdentity = 0x80004002
)

type Table [tableSize]uintptr

type Object struct {
	methods    *Table
	references atomic.Int32
	interfaces map[windows.GUID]*win32.Object
}

func NewTable(methods map[int]any) *Table {
	table := &Table{}
	missing := windows.NewCallback(func(*Object) uintptr { return NotImplemented })
	for index := range table {
		table[index] = missing
	}
	table[queryInterface] = windows.NewCallback(find)
	table[addReference] = windows.NewCallback(func(o *Object) uintptr { return uintptr(o.references.Add(1)) })
	table[release] = windows.NewCallback(func(o *Object) uintptr { return uintptr(o.references.Add(-1)) })
	for index, method := range methods {
		table[index] = windows.NewCallback(method)
	}
	return table
}

func (o *Object) Become(table *Table) *win32.Object {
	o.methods = table
	o.references.Store(1)
	return o.Pointer()
}

func (o *Object) Pointer() *win32.Object { return (*win32.Object)(unsafe.Pointer(o)) }

func (o *Object) Offer(identifier windows.GUID, other *win32.Object) {
	if o.interfaces == nil {
		o.interfaces = map[windows.GUID]*win32.Object{}
	}
	o.interfaces[identifier] = other
}

func (o *Object) References() int { return int(o.references.Load()) }

func find(o *Object, identifier *windows.GUID, found **win32.Object) uintptr {
	offered, known := o.interfaces[*identifier]
	if !known {
		*found = nil
		return unknownIdentity
	}
	offered.Value(addReference)
	*found = offered
	return Succeeded
}
