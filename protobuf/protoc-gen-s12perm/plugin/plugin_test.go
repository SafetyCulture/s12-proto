package plugin_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/SafetyCulture/s12-proto/protobuf/protoc-gen-s12perm/plugin"
	"github.com/SafetyCulture/s12-proto/s12/flags/permissions"
)

type method struct {
	name      string
	streaming bool
	flags     []string
	scope     string
	aliases   [][2]string // flag, alias
}

// alias builds a FlagAlias, leaving a field unset when it is empty.
func alias(flag, a string) *permissions.FlagAlias {
	fa := &permissions.FlagAlias{}
	if flag != "" {
		fa.Flag = proto.String(flag)
	}
	if a != "" {
		fa.Alias = proto.String(a)
	}
	return fa
}

// generate runs the plugin over one file holding service Svc with the given
// methods. The request is marshalled and parsed back so the method options
// reach the plugin as bytes, as they do from protoc.
func generate(t *testing.T, methods ...method) *pluginpb.CodeGeneratorResponse {
	t.Helper()

	svc := &descriptorpb.ServiceDescriptorProto{Name: proto.String("Svc")}
	for _, m := range methods {
		opts := &descriptorpb.MethodOptions{}
		if len(m.flags) > 0 {
			proto.SetExtension(opts, permissions.E_RequiredFlags, m.flags)
		}
		if m.scope != "" {
			proto.SetExtension(opts, permissions.E_RequiredScope, m.scope)
		}
		if len(m.aliases) > 0 {
			var aliases []*permissions.FlagAlias
			for _, a := range m.aliases {
				aliases = append(aliases, alias(a[0], a[1]))
			}
			proto.SetExtension(opts, permissions.E_RequiredFlagAliases, aliases)
		}
		svc.Method = append(svc.Method, &descriptorpb.MethodDescriptorProto{
			Name:            proto.String(m.name),
			InputType:       proto.String(".test.Msg"),
			OutputType:      proto.String(".test.Msg"),
			ServerStreaming: proto.Bool(m.streaming),
			Options:         opts,
		})
	}

	file := &descriptorpb.FileDescriptorProto{
		Name:        proto.String("test/test.proto"),
		Package:     proto.String("test"),
		Syntax:      proto.String("proto3"),
		Dependency:  []string{"s12/flags/permissions/permissions.proto"},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Msg")}},
		Service:     []*descriptorpb.ServiceDescriptorProto{svc},
		Options:     &descriptorpb.FileOptions{GoPackage: proto.String("example.com/test")},
	}

	raw, err := proto.Marshal(&pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{file.GetName()},
		ProtoFile: []*descriptorpb.FileDescriptorProto{
			protodesc.ToFileDescriptorProto(descriptorpb.File_google_protobuf_descriptor_proto),
			protodesc.ToFileDescriptorProto(permissions.File_s12_flags_permissions_permissions_proto),
			file,
		},
	})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req := &pluginpb.CodeGeneratorRequest{}
	if err := proto.Unmarshal(raw, req); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}

	p, err := protogen.Options{}.New(req)
	if err != nil {
		t.Fatalf("new plugin: %v", err)
	}
	for _, f := range p.Files {
		if f.Generate {
			plugin.GenerateFile(p, f)
		}
	}
	return p.Response()
}

func generatedCode(t *testing.T, methods ...method) string {
	t.Helper()
	resp := generate(t, methods...)
	if resp.Error != nil {
		t.Fatalf("generation failed: %s", resp.GetError())
	}
	if len(resp.File) != 1 {
		t.Fatalf("generated %d files, want 1", len(resp.File))
	}
	return resp.File[0].GetContent()
}

func assertContains(t *testing.T, code string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(code, w) {
			t.Errorf("generated code is missing\n\t%s\ngot:\n%s", w, code)
		}
	}
}

func TestAliasAcceptsFlagOrAlias(t *testing.T) {
	code := generatedCode(t,
		method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"write:example", "write:legacy"}}},
		method{name: "Stream", streaming: true, flags: []string{"write:example"}, aliases: [][2]string{{"write:example", "write:legacy"}}},
	)
	checks := []string{
		`flagOK0 := c.HasPermission(jwtclaims.Permission("write:example"))`,
		`aliasOK0 = !flagOK0 && c.HasPermission(jwtclaims.Permission("write:legacy"))`,
		`if !(flagOK0 || aliasOK0) {`,
	}
	for _, check := range checks {
		if n := strings.Count(code, check); n != 2 {
			t.Errorf("found\n\t%s\n%d times, want once per interceptor:\n%s", check, n, code)
		}
	}
	assertContains(t, code, `"/test.Svc/Unary"`, `"/test.Svc/Stream"`)
}

func TestAliasOnOneOfTwoFlags(t *testing.T) {
	code := generatedCode(t, method{
		name:    "Unary",
		flags:   []string{"read:users", "write:example"},
		aliases: [][2]string{{"write:example", "write:legacy"}},
	})
	assertContains(t, code,
		`flagOK0 := c.HasPermission(jwtclaims.Permission("write:example"))`,
		`aliasOK0 = !flagOK0 && c.HasPermission(jwtclaims.Permission("write:legacy"))`,
		`if !(c.HasPermission(jwtclaims.Permission("read:users")) && (flagOK0 || aliasOK0)) {`,
	)
}

func TestAliasesOnEveryFlag(t *testing.T) {
	code := generatedCode(t, method{
		name:    "Unary",
		flags:   []string{"read:users", "write:example"},
		aliases: [][2]string{{"write:example", "write:legacy"}, {"read:users", "read:people"}},
	})
	assertContains(t, code,
		`flagOK0 := c.HasPermission(jwtclaims.Permission("read:users"))`,
		`aliasOK0 = !flagOK0 && c.HasPermission(jwtclaims.Permission("read:people"))`,
		`flagOK1 := c.HasPermission(jwtclaims.Permission("write:example"))`,
		`aliasOK1 = !flagOK1 && c.HasPermission(jwtclaims.Permission("write:legacy"))`,
		`if !((flagOK0 || aliasOK0) && (flagOK1 || aliasOK1)) {`,
		`s12permSvcLogAliasUse("/test.Svc/Unary", "read:users", "read:people")`,
		`s12permSvcLogAliasUse("/test.Svc/Unary", "write:example", "write:legacy")`,
	)
}

func TestNoAliasesKeepsSingleHasPermissionCall(t *testing.T) {
	code := generatedCode(t,
		method{name: "Aliased", flags: []string{"write:example"}, aliases: [][2]string{{"write:example", "write:legacy"}}},
		method{name: "Plain", flags: []string{"read:users", "write:example"}},
	)
	assertContains(t, code,
		`if !scopes.IsAdmin() && !c.HasPermission(jwtclaims.Permission("read:users"), jwtclaims.Permission("write:example")) {`,
	)
}

func TestAliasUseLoggedOnlyForAliasedMethods(t *testing.T) {
	code := generatedCode(t,
		method{name: "Aliased", flags: []string{"write:example"}, aliases: [][2]string{{"write:example", "write:legacy"}}},
		method{name: "Plain", flags: []string{"read:users"}},
	)
	assertContains(t, code,
		`if aliasOK0 {`,
		`s12permSvcLogAliasUse("/test.Svc/Aliased", "write:example", "write:legacy")`,
		`var s12permSvcAliasUses sync.Map`,
		`log.Printf("s12perm: %s admitted on alias %q for flag %q", method, alias, flag)`,
	)
	if n := strings.Count(code, `s12permSvcLogAliasUse("`); n != 1 {
		t.Errorf("found %d alias-use log calls, want 1 for the one aliased unary method:\n%s", n, code)
	}

	plain := generatedCode(t,
		method{name: "Plain", flags: []string{"read:users"}},
		method{name: "Stream", streaming: true, flags: []string{"write:example"}},
	)
	for _, unwanted := range []string{"sync", "LogAliasUse", "AliasUses", "aliasOK", "flagOK"} {
		if strings.Contains(plain, unwanted) {
			t.Errorf("generated code without aliases contains %q:\n%s", unwanted, plain)
		}
	}
}

func TestAliasUseLoggedAfterScopeCheck(t *testing.T) {
	code := generatedCode(t,
		method{name: "Unary", flags: []string{"write:example"}, scope: "user", aliases: [][2]string{{"write:example", "write:legacy"}}},
		method{name: "Stream", streaming: true, flags: []string{"write:example"}, scope: "user", aliases: [][2]string{{"write:example", "write:legacy"}}},
	)
	for _, m := range []string{"Unary", "Stream"} {
		body := code[strings.Index(code, `if info.FullMethod == "/test.Svc/`+m+`"`):]
		flagCheck := strings.Index(body, `if !(flagOK0 || aliasOK0) {`)
		scopeCheck := strings.Index(body, `if !scopes.Contains("user") {`)
		logCall := strings.Index(body, `s12permSvcLogAliasUse("/test.Svc/`+m+`"`)
		if flagCheck < 0 || scopeCheck < flagCheck || logCall < scopeCheck {
			t.Errorf("%s: want the flag check, then the scope check, then the alias-use log; got offsets %d, %d, %d:\n%s",
				m, flagCheck, scopeCheck, logCall, code)
		}
	}
}

func TestSharedAliasAcrossFlags(t *testing.T) {
	code := generatedCode(t, method{
		name:    "Unary",
		flags:   []string{"write:a", "write:b"},
		aliases: [][2]string{{"write:a", "write:legacy"}, {"write:b", "write:legacy"}},
	})
	assertContains(t, code,
		`aliasOK0 = !flagOK0 && c.HasPermission(jwtclaims.Permission("write:legacy"))`,
		`aliasOK1 = !flagOK1 && c.HasPermission(jwtclaims.Permission("write:legacy"))`,
		`if !((flagOK0 || aliasOK0) && (flagOK1 || aliasOK1)) {`,
	)
}

func TestValidAliasesGenerate(t *testing.T) {
	tests := []struct {
		name   string
		method method
	}{
		{
			name:   "camelCase domains",
			method: method{name: "Unary", flags: []string{"read:pathsAccess"}, aliases: [][2]string{{"read:pathsAccess", "read:reportPreferences"}}},
		},
		{
			name:   "admin privilege on both",
			method: method{name: "Unary", flags: []string{"admin:paths"}, aliases: [][2]string{{"admin:paths", "admin:training"}}},
		},
		{
			name:   "shared alias domain at different privileges",
			method: method{name: "Unary", flags: []string{"write:a", "write:b"}, aliases: [][2]string{{"write:a", "write:legacy"}, {"write:b", "admin:legacy"}}},
		},
		{
			name:   "alias tightens its flag within a domain",
			method: method{name: "Unary", flags: []string{"admin:foo"}, aliases: [][2]string{{"admin:foo", "write:foo"}}},
		},
		{
			name:   "alias in the domain of another required flag",
			method: method{name: "Unary", flags: []string{"write:paths", "read:training"}, aliases: [][2]string{{"write:paths", "write:training"}}},
		},
		{
			name:   "alias below another required flag in its domain",
			method: method{name: "Unary", flags: []string{"write:a", "admin:b"}, aliases: [][2]string{{"write:a", "read:b"}}},
		},
		{
			name:   "malformed unaliased required flag is left alone",
			method: method{name: "Unary", flags: []string{"write:example", "Legacy Flag"}, aliases: [][2]string{{"write:example", "write:legacy"}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			generatedCode(t, tt.method)
		})
	}
}

func TestInvalidAliasesFailGeneration(t *testing.T) {
	tests := []struct {
		name    string
		method  method
		wantErr string
	}{
		{
			name:    "flag not in required_flags",
			method:  method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"write:other", "write:legacy"}}},
			wantErr: `flag "write:other" is not one of the method's required_flags`,
		},
		{
			name:    "alias on a method without required_flags",
			method:  method{name: "Unary", aliases: [][2]string{{"write:example", "write:legacy"}}},
			wantErr: `flag "write:example" is not one of the method's required_flags`,
		},
		{
			name: "more than one alias for a flag",
			method: method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{
				{"write:example", "write:legacy"},
				{"write:example", "write:older"},
			}},
			wantErr: `flag "write:example" has more than one alias ("write:legacy" and "write:older")`,
		},
		{
			name:    "alias equals its flag",
			method:  method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"write:example", "write:example"}}},
			wantErr: `flag "write:example" is aliased to itself`,
		},
		{
			name:    "alias is another required flag",
			method:  method{name: "Unary", flags: []string{"write:example", "read:users"}, aliases: [][2]string{{"write:example", "read:users"}}},
			wantErr: `alias "read:users" of flag "write:example" is also a required flag`,
		},
		{
			name: "duplicate flag and alias pair",
			method: method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{
				{"write:example", "write:legacy"},
				{"write:example", "write:legacy"},
			}},
			wantErr: `flag "write:example" has duplicate alias "write:legacy"`,
		},
		{
			name:    "empty FlagAlias",
			method:  method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"", ""}}},
			wantErr: `an entry has neither a flag nor an alias`,
		},
		{
			name:    "empty flag",
			method:  method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"", "write:legacy"}}},
			wantErr: `alias "write:legacy" has no flag`,
		},
		{
			name:    "empty alias",
			method:  method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"write:example", ""}}},
			wantErr: `flag "write:example" has an empty alias`,
		},
		{
			name:    "alias privilege unknown",
			method:  method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"write:example", "manage:training"}}},
			wantErr: `alias "manage:training" of flag "write:example" is not a <privilege>:<domain> claim`,
		},
		{
			name:    "alias privilege not lowercase",
			method:  method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"write:example", "Write:legacy"}}},
			wantErr: `alias "Write:legacy" of flag "write:example" is not a <privilege>:<domain> claim`,
		},
		{
			name:    "alias without a domain separator",
			method:  method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"write:example", "legacy"}}},
			wantErr: `alias "legacy" of flag "write:example" is not a <privilege>:<domain> claim`,
		},
		{
			name:    "alias with an empty domain",
			method:  method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"write:example", "write:"}}},
			wantErr: `alias "write:" of flag "write:example" is not a <privilege>:<domain> claim`,
		},
		{
			name:    "alias with an extra colon",
			method:  method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"write:example", "write:legacy:extra"}}},
			wantErr: `alias "write:legacy:extra" of flag "write:example" is not a <privilege>:<domain> claim`,
		},
		{
			name:    "alias with trailing whitespace",
			method:  method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"write:example", "write:legacy "}}},
			wantErr: `alias "write:legacy " of flag "write:example" is not a <privilege>:<domain> claim`,
		},
		{
			name:    "alias with leading whitespace",
			method:  method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"write:example", " write:legacy"}}},
			wantErr: `alias " write:legacy" of flag "write:example" is not a <privilege>:<domain> claim`,
		},
		{
			name:    "alias with inner whitespace",
			method:  method{name: "Unary", flags: []string{"write:example"}, aliases: [][2]string{{"write:example", "write:leg acy"}}},
			wantErr: `alias "write:leg acy" of flag "write:example" is not a <privilege>:<domain> claim`,
		},
		{
			name:    "flag privilege unknown",
			method:  method{name: "Unary", flags: []string{"manage:example"}, aliases: [][2]string{{"manage:example", "write:legacy"}}},
			wantErr: `flag "manage:example" is not a <privilege>:<domain> claim`,
		},
		{
			name:    "flag privilege not lowercase",
			method:  method{name: "Unary", flags: []string{"Write:example"}, aliases: [][2]string{{"Write:example", "write:legacy"}}},
			wantErr: `flag "Write:example" is not a <privilege>:<domain> claim`,
		},
		{
			name:    "flag without a domain separator",
			method:  method{name: "Unary", flags: []string{"example"}, aliases: [][2]string{{"example", "write:legacy"}}},
			wantErr: `flag "example" is not a <privilege>:<domain> claim`,
		},
		{
			name:    "flag with an extra colon",
			method:  method{name: "Unary", flags: []string{"write:example:extra"}, aliases: [][2]string{{"write:example:extra", "write:legacy"}}},
			wantErr: `flag "write:example:extra" is not a <privilege>:<domain> claim`,
		},
		{
			name:    "streaming method",
			method:  method{name: "Stream", streaming: true, flags: []string{"write:example"}, aliases: [][2]string{{"write:example", "write:example"}}},
			wantErr: `flag "write:example" is aliased to itself`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := generate(t, tt.method)
			if resp.Error == nil {
				t.Fatalf("generation succeeded, want an error containing %q", tt.wantErr)
			}
			wantPrefix := "s12perm: test.Svc." + tt.method.name + ": required_flag_aliases: "
			if got := resp.GetError(); !strings.HasPrefix(got, wantPrefix) || !strings.Contains(got, tt.wantErr) {
				t.Errorf("error = %q, want prefix %q containing %q", got, wantPrefix, tt.wantErr)
			}
			if len(resp.File) != 0 {
				t.Errorf("generated %d files alongside the error, want none", len(resp.File))
			}
		})
	}
}
