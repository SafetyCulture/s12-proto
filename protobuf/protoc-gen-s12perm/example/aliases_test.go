package example_test

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"sc-go.io/pkg/credentials"
	"sc-go.io/pkg/jwtclaims"

	"github.com/SafetyCulture/s12-proto/protobuf/protoc-gen-s12perm/example"
)

type aliasCase struct {
	name        string
	scope       []string
	permissions []jwtclaims.Permission
	shouldErr   bool
}

// Aliases/Unary and Aliases/ServerStream require write:example, aliased to write:legacy.
var singleAliasCases = [...]aliasCase{
	{
		name:        "holding the flag should not return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:example"},
	},
	{
		name:        "holding the alias should not return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:legacy"},
	},
	{
		name:        "a higher level of the flag should not return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"admin:example"},
	},
	{
		name:        "a higher level of the alias should not return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"admin:legacy"},
	},
	{
		name:        "a lower level of the alias should return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"read:legacy"},
		shouldErr:   true,
	},
	{
		name:        "holding neither should return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:folders"},
		shouldErr:   true,
	},
	{
		name:        "empty permissions should return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{},
		shouldErr:   true,
	},
	{
		name:        "admin scope should bypass the permission check",
		scope:       []string{"admin"},
		permissions: []jwtclaims.Permission{},
	},
}

// Aliases/OneOfTwoAliased requires write:example (aliased to write:legacy) and read:users.
var oneOfTwoAliasedCases = [...]aliasCase{
	{
		name:        "the flag and the unaliased flag should not return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:example", "read:users"},
	},
	{
		name:        "the alias and the unaliased flag should not return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:legacy", "read:users"},
	},
	{
		name:        "a higher level of the alias and the unaliased flag should not return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"admin:legacy", "read:users"},
	},
	{
		name:        "the alias alone should return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:legacy"},
		shouldErr:   true,
	},
	{
		name:        "the flag alone should return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:example"},
		shouldErr:   true,
	},
	{
		name:        "the unaliased flag alone should return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"read:users"},
		shouldErr:   true,
	},
	{
		name:        "admin scope should bypass the permission check",
		scope:       []string{"admin"},
		permissions: []jwtclaims.Permission{},
	},
}

// Aliases/SharedAlias requires write:a and write:b, both aliased to write:legacy.
var sharedAliasCases = [...]aliasCase{
	{
		name:        "the shared alias alone should not return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:legacy"},
	},
	{
		name:        "both flags should not return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:a", "write:b"},
	},
	{
		name:        "one flag and the shared alias should not return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:a", "write:legacy"},
	},
	{
		name:        "a higher level of the shared alias should not return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"admin:legacy"},
	},
	{
		name:        "a lower level of the shared alias should return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"read:legacy"},
		shouldErr:   true,
	},
	{
		name:        "one flag alone should return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:a"},
		shouldErr:   true,
	},
	{
		name:        "the other flag alone should return an error",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:b"},
		shouldErr:   true,
	},
	{
		name:        "admin scope should bypass the permission check",
		scope:       []string{"admin"},
		permissions: []jwtclaims.Permission{},
	},
}

func aliasCaseContext(tt aliasCase) context.Context {
	ctx := context.WithValue(context.Background(), credentials.ContextKeyCredentialsScope, credentials.Scope(tt.scope))
	return context.WithValue(ctx, jwtclaims.ContextKeyS12JWTClaims, jwtclaims.S12JWTClaims{Permissions: tt.permissions})
}

func runUnaryAliasCases(t *testing.T, method string, cases []aliasCase) {
	t.Helper()
	interceptor := example.AliasesPermissionsUnaryInterceptor()
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			handled := false
			handler := func(_ context.Context, _ interface{}) (interface{}, error) {
				handled = true
				return nil, nil
			}
			_, err := interceptor(aliasCaseContext(tt), nil, &grpc.UnaryServerInfo{FullMethod: method}, handler)
			checkResult(t, err, tt.shouldErr)
			if wantHandled := !tt.shouldErr; handled != wantHandled {
				t.Errorf("Handler ran = %v, want %v", handled, wantHandled)
			}
		})
	}
}

func TestAliasesPermissionsUnaryInterceptor(t *testing.T) {
	runUnaryAliasCases(t, "/example.Aliases/Unary", singleAliasCases[:])
}

func TestAliasesOneOfTwoAliasedPermissionsUnaryInterceptor(t *testing.T) {
	runUnaryAliasCases(t, "/example.Aliases/OneOfTwoAliased", oneOfTwoAliasedCases[:])
}

func TestAliasesSharedAliasPermissionsUnaryInterceptor(t *testing.T) {
	runUnaryAliasCases(t, "/example.Aliases/SharedAlias", sharedAliasCases[:])
}

func TestAliasesPermissionsStreamInterceptor(t *testing.T) {
	interceptor := example.AliasesPermissionsStreamInterceptor()
	for _, tt := range singleAliasCases {
		t.Run(tt.name, func(t *testing.T) {
			handled := false
			handler := func(_ interface{}, _ grpc.ServerStream) error {
				handled = true
				return nil
			}
			info := &grpc.StreamServerInfo{FullMethod: "/example.Aliases/ServerStream"}
			err := interceptor(nil, stubServerStream{ctx: aliasCaseContext(tt)}, info, handler)
			checkResult(t, err, tt.shouldErr)
			if wantHandled := !tt.shouldErr; handled != wantHandled {
				t.Errorf("Handler ran = %v, want %v", handled, wantHandled)
			}
		})
	}
}
