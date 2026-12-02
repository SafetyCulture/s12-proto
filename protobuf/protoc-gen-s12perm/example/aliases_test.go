package example_test

import (
	"bytes"
	"context"
	"log"
	"os"
	"os/exec"
	"strings"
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

// captureLog sends the standard logger to a buffer, without timestamps, until
// the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	out, flags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(out)
		log.SetFlags(flags)
	})
	return &buf
}

// Aliases/LogsAliasUse and Aliases/LogsAliasUseStream require write:example,
// aliased to write:legacy. The alias-use log fires once per process, so each
// sequence runs alone in a fresh test process, and its steps run in order.
var aliasUseLogSteps = [...]struct {
	name        string
	scope       []string
	permissions []jwtclaims.Permission
	shouldErr   bool
	wantLog     string
}{
	{
		name:        "holding the flag should not log alias use",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:example"},
	},
	{
		name:        "a denied call should log only the denial",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:folders"},
		shouldErr:   true,
		wantLog:     "s12perm: claims does not contain the required permissions\n",
	},
	{
		name:        "admin scope holding the alias should not log alias use",
		scope:       []string{"admin"},
		permissions: []jwtclaims.Permission{"write:legacy"},
	},
	{
		name:        "the first call admitted on the alias should log once",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:legacy"},
		wantLog:     `s12perm: METHOD admitted on alias "write:legacy" for flag "write:example"` + "\n",
	},
	{
		name:        "a repeat call admitted on the alias should not log again",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:legacy"},
	},
	{
		name:        "the flag and the alias together should not log alias use",
		scope:       []string{"user"},
		permissions: []jwtclaims.Permission{"write:example", "write:legacy"},
	},
}

const freshProcessEnv = "S12PERM_EXAMPLE_FRESH_PROCESS"

// inFreshProcess reports whether this process is a rerun of the calling test
// alone. When it is not, it starts that rerun in a new process and fails the
// test if the rerun fails.
func inFreshProcess(t *testing.T) bool {
	t.Helper()
	if os.Getenv(freshProcessEnv) == t.Name() {
		return true
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1", "-test.v")
	cmd.Env = append(os.Environ(), freshProcessEnv+"="+t.Name())
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()+" ") {
		t.Fatalf("%s in a fresh process: %v\n%s", t.Name(), err, out)
	}
	return false
}

func TestAliasUseLogUnaryInterceptor(t *testing.T) {
	if !inFreshProcess(t) {
		return
	}
	const method = "/example.Aliases/LogsAliasUse"
	interceptor := example.AliasesPermissionsUnaryInterceptor()
	handler := func(_ context.Context, _ interface{}) (interface{}, error) { return nil, nil }
	for _, tt := range aliasUseLogSteps {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureLog(t)
			ctx := aliasCaseContext(aliasCase{scope: tt.scope, permissions: tt.permissions})
			_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: method}, handler)
			checkResult(t, err, tt.shouldErr)
			if want := strings.ReplaceAll(tt.wantLog, "METHOD", method); buf.String() != want {
				t.Errorf("log output = %q, want %q", buf.String(), want)
			}
		})
	}
}

func TestAliasUseLogStreamInterceptor(t *testing.T) {
	if !inFreshProcess(t) {
		return
	}
	const method = "/example.Aliases/LogsAliasUseStream"
	interceptor := example.AliasesPermissionsStreamInterceptor()
	handler := func(_ interface{}, _ grpc.ServerStream) error { return nil }
	for _, tt := range aliasUseLogSteps {
		t.Run(tt.name, func(t *testing.T) {
			buf := captureLog(t)
			ctx := aliasCaseContext(aliasCase{scope: tt.scope, permissions: tt.permissions})
			err := interceptor(nil, stubServerStream{ctx: ctx}, &grpc.StreamServerInfo{FullMethod: method}, handler)
			checkResult(t, err, tt.shouldErr)
			if want := strings.ReplaceAll(tt.wantLog, "METHOD", method); buf.String() != want {
				t.Errorf("log output = %q, want %q", buf.String(), want)
			}
		})
	}
}
