package testdata

import "errors"

// 1. Direct pointer constructor
type SimpleService struct {
	Name string
}

func NewSimpleService(name string) *SimpleService {
	return &SimpleService{Name: name}
}

func (s *SimpleService) GetName() string {
	return s.Name
}

// 2. Interface-returning constructor with unexported struct
type RepoInterface interface {
	Find(id string) (string, error)
}

type unexportedRepo struct {
	store map[string]string
}

func NewUnexportedRepo() RepoInterface {
	return &unexportedRepo{
		store: make(map[string]string),
	}
}

func (r *unexportedRepo) Find(id string) (string, error) {
	if val, ok := r.store[id]; ok {
		return val, nil
	}
	return "", errors.New("not found")
}

// 3. Multi-return constructor (*T, func(), error)
type ResourceComponent struct {
	Active bool
}

func NewResourceComponent() (*ResourceComponent, func(), error) {
	c := &ResourceComponent{Active: true}
	cleanup := func() { c.Active = false }
	return c, cleanup, nil
}

func (c *ResourceComponent) IsActive() bool {
	return c.Active
}

// 4. Pure DTO / Model with NO constructor
type UserRequestDTO struct {
	UserID string
	Email  string
}

func (d *UserRequestDTO) Validate() bool {
	return len(d.UserID) > 0
}

// 5. Component with constructor BUT explicit nil guard in method
type GuardedComponent struct {
	Config string
}

func NewGuardedComponent(cfg string) *GuardedComponent {
	return &GuardedComponent{Config: cfg}
}

func (g *GuardedComponent) GetConfigSafe() string {
	if g == nil {
		return "default"
	}
	return g.Config
}
