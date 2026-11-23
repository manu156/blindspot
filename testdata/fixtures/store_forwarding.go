package testdata

type UserReq struct {
	UserID string
	Role   string
}

// SafeLocalAllocClosure allocates a struct, captures it in a closure, and accesses a field.
// Path-sensitive store forwarding must prove this safe (0 issues).
func SafeLocalAllocClosure() string {
	req := &UserReq{UserID: "123"}
	closure := func() {
		_ = req.Role
	}
	closure()
	return req.UserID
}

// BadReassignNil allocates a struct, but along the cond=true path reassigns it to nil.
// Store forwarding must identify that on cond=true, req == nil reaches req.UserID.
func BadReassignNil(cond bool) string {
	req := &UserReq{UserID: "123"}
	if cond {
		req = nil
	}
	return req.UserID
}

// BadReassignNilWithClosure uses a storage cell (**UserReq) due to closure capture,
// and reassigns to nil on cond=true.
func BadReassignNilWithClosure(cond bool) string {
	req := &UserReq{UserID: "123"}
	closure := func() {
		_ = req
	}
	closure()
	if cond {
		req = nil
	}
	return req.UserID
}

// BadUninitialized leaves a pointer variable uninitialized before accessing a field.
// Store forwarding must identify that req has reaching value nil.
func BadUninitialized() string {
	var req *UserReq
	closure := func() {
		_ = req
	}
	closure()
	return req.UserID
}

func externalMutator(r **UserReq) {}

// BadEscapedAddress passes the address of req (&req) to externalMutator.
// Because req escapes by address, store forwarding must conservatively fall back.
func BadEscapedAddress() string {
	var req *UserReq
	externalMutator(&req)
	return req.UserID
}

// SafeSliceAccess checks len(items) == 0 before accessing items[0].
func SafeSliceAccess(items []string) string {
	if len(items) == 0 {
		return ""
	}
	return items[0]
}

// BadSliceAccess accesses items[0] without a length check.
func BadSliceAccess(items []string) string {
	return items[0]
}

// EmbeddedValuePermission is a struct embedded by value.
type EmbeddedValuePermission struct {
	CanAdd bool
}

// RequestWithValueEmbed embeds EmbeddedValuePermission by value.
type RequestWithValueEmbed struct {
	Title string
	EmbeddedValuePermission
}

// SafeValueEmbed accesses a field inside an embedded value struct.
// Because r is an allocated struct and EmbeddedValuePermission is embedded by value,
// r.CanAdd is guaranteed non-nil.
func SafeValueEmbed() bool {
	r := &RequestWithValueEmbed{}
	r.CanAdd = true
	return r.CanAdd
}

// RequestWithPointerEmbed embeds EmbeddedValuePermission as a pointer.
type RequestWithPointerEmbed struct {
	Title string
	*EmbeddedValuePermission
}

// BadPointerEmbed accesses a field inside an uninitialized embedded pointer struct.
// Because r.EmbeddedValuePermission is nil, r.CanAdd causes a runtime panic.
func BadPointerEmbed() bool {
	r := &RequestWithPointerEmbed{}
	return r.CanAdd
}
