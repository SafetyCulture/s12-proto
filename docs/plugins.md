# Plugin Reference

This document describes each `protoc` plugin provided by this repository.

---

## protoc-gen-govalidator

**Purpose**: Generates field-level validation code for Go from proto annotations defined in `s12/protobuf/proto/`.

**Generates**: `*.validator.pb.go` — a `Validate()` method on each message that enforces rules such as `required`, `min_length`, `max_length`, `regex`, `prefix`, `url`, and more.

**Install**:
```sh
go install github.com/SafetyCulture/s12-proto/protobuf/protoc-gen-govalidator@latest
```

**Usage**:
```sh
protoc \
  -I. \
  --go_out=paths=source_relative:. \
  --govalidator_out=paths=source_relative:. \
  path/to/*.proto
```

---

## protoc-gen-s12perm

**Purpose**: Generates gRPC permission interceptors from proto service annotations. Enforces RBAC rules at the transport layer for gRPC services using SafetyCulture's permission model.

**Generates**: `*.perm.pb.go` — server interceptors that check permissions defined via `s12/flags/permissions/` annotations on each RPC method.

**Install**:
```sh
go install github.com/SafetyCulture/s12-proto/protobuf/protoc-gen-s12perm@latest
```

**Usage**:
```sh
protoc \
  -I. \
  --s12perm_out=paths=source_relative:. \
  path/to/*.proto
```

**Claim aliases**: `required_flag_aliases` lets one required flag also be satisfied by one other claim, to migrate a method from an old claim to a new one without locking out holders of the old claim. Declare the new claim in `required_flags`, alias the old one, and delete the alias once the old claim's holders have moved over. It is a migration aid, not a general OR:

```proto
rpc PublishExample(Request) returns (Response) {
  option (s12.flags.permissions.required_flags) = "admin:example";
  option (s12.flags.permissions.required_flag_aliases) = { flag: "admin:example" alias: "admin:legacy" };
}
```

The flag and its alias are each checked with `HasPermission`, so a higher level of either satisfies it, and every required flag must still be met. A method without aliases generates the same code as before aliases existed.

Generation fails when:

- an entry leaves its flag or alias empty, or names a flag that isn't in `required_flags`
- a flag has more than one alias, or lists the same alias twice
- an alias equals its own flag, or another of the method's `required_flags`. In the second case every caller who meets that other flag would meet the aliased one too.
- an aliased flag or an alias isn't a `<privilege>:<domain>` claim, where the privilege is exactly `read`, `write` or `admin` (lowercase) and the domain is non-empty and case-sensitive (`reportPreferences` is valid), with no whitespace and no further `:`. `HasPermission` ignores a held claim that doesn't parse and refuses a required one, so a malformed alias would lock out every holder of the old claim. Required flags without an alias aren't checked.

Domains aren't restricted. An alias may sit in its own flag's domain, to tighten a privilege during a backfill (`admin:foo` aliased to `write:foo`), or in the domain of another required flag (`write:paths` aliased to `write:training` next to a required `read:training`). Privileges stack within a domain (`admin` > `write` > `read`), so check what such an alias admits: with `required_flags` `write:a` and `admin:b`, aliasing `write:a` to `read:b` lets every holder of `admin:b` in without `write:a`.

**Sharing an alias**: two flags on one method may name the same alias. This is the supported way to split one old claim into two new ones:

```proto
rpc UpdateExample(Request) returns (Response) {
  option (s12.flags.permissions.required_flags) = "write:a";
  option (s12.flags.permissions.required_flags) = "write:b";
  option (s12.flags.permissions.required_flag_aliases) = { flag: "write:a" alias: "write:legacy" };
  option (s12.flags.permissions.required_flag_aliases) = { flag: "write:b" alias: "write:legacy" };
}
```

A holder of `write:legacy` alone satisfies both flags, as does `write:a` with `write:b`, or either new claim with `write:legacy`. Shared aliases may also differ in privilege within their own domain (`write:legacy` on one flag, `admin:legacy` on another).

**Upgrade order**: upgrade `protoc-gen-s12perm` first, or together with `s12/flags/permissions/permissions.proto`, before adding an alias. An older plugin doesn't know extension `20102`, so it generates without error but ignores the alias, locking out holders of the old claim. Upgrading the plugin alone is safe, since output for methods without aliases doesn't change.

**Logging alias use**: when a call is admitted because its alias holds and its flag doesn't, the generated interceptor logs, through the standard `log` package:

```text
s12perm: /example.v1.ExampleService/PublishExample admitted on alias "admin:legacy" for flag "admin:example"
```

It logs once per process for each method, flag and alias, so a service still mostly serving holders of the old claim doesn't log every request. Calls admitted by the flag itself, admin-scope calls and denied calls don't log it. Files whose methods have no aliases don't get the logging code.

**Retiring an alias**: the line is logged once per process, and only for calls that are admitted, so its absence shows that no admitted call relied on the alias only if your logs cover every instance from the moment it started. Once logged, later alias use by the same process is silent, so a line that has aged out of retention, or a window that starts after an instance did, proves nothing. A caller holding the alias but missing another required flag is denied and logs only the denial, so silence says nothing about it. Retire an alias once the permission backfill to the new claim is confirmed, and use the log as a check on that: after a deploy, collect each new instance's log from its start; once no old instance is left, no line across the new instances means no call they admitted has needed the alias. Calls an old instance served during the rollout aren't covered, since it may have logged before the deploy and stayed silent since. The check also relies on the first line having been collected, because a process doesn't log it again.

---

## protoc-gen-logger

**Purpose**: Generates structured logging support for gRPC services.

**Generates**: `*.logger.pb.go` — logging hooks for RPC methods.

**Install**:
```sh
go install github.com/SafetyCulture/s12-proto/protobuf/protoc-gen-logger@latest
```

**Usage**:
```sh
protoc \
  -I. \
  --logger_out=. \
  path/to/*.proto
```

---

## protoc-gen-gogrpcmock

**Purpose**: Generates mock gRPC server implementations for use in tests.

**Generates**: `*.mock.pb.go` — mock implementations of gRPC service interfaces.

**Install**:
```sh
go install github.com/SafetyCulture/s12-proto/protobuf/protoc-gen-gogrpcmock@latest
```

**Usage**:
```sh
protoc \
  -I. \
  --gogo_out=plugin=grpc=:. \
  --gogrpcmock_out=. \
  path/to/*.proto
```

---

## protoc-gen-cruxclient (C++)

**Status**: Frozen. This plugin does not get new options. The options `swift_module`, `kotlin_package` and `kotlin_messages` are in `protoc-gen-cruxclient-go` only.

**Purpose**: Generates C++ client code, mock servers, and Djinni cross-language bindings (ObjC, JNI) from proto service definitions. Targets the CRUX Engine mobile client SDK.

**Generates**: `.crux.api.h`, `.crux.api.cc`, `.mock.h`, `.djinni.yaml`, `.djinni.objc.h`, `.djinni.jni.h`

**Install** (requires C++17 toolchain, protobuf, and gRPC libraries):
```sh
make install-cruxclient
```

---

## protoc-gen-cruxclient-go

**Purpose**: Go port of `protoc-gen-cruxclient`, on the `bufbuild/protoplugin` framework — no C++ toolchain required. With no option, the `.mock.h` file and the Djinni files are the output of `protoc-gen-cruxclient` on `master`. The `.crux.api.h` and `.crux.api.cc` files differ: the generated API classes call the crux RPC transport seam of `crux_engine_client_support.h` with crux-owned types, not a gRPC stub. The options below are only in this plugin.

**Generates**: `.crux.api.h`, `.crux.api.cc`, `.mock.h`, `.djinni.yaml`, `.djinni.objc.h`, `.djinni.jni.h`, and `.djinni.swiftxx.h` (only with the `swift_module` option), `.djinni.kotlin.jni.h` (only with the `kotlin_package` option), and one `.pb.kt` file for each proto file with a message or an enum, with the runtime file `<root>/wire/S12Wire.kt` and the shrinker keep rules `<root>/s12kt.pro` (only with the `kotlin_messages` option), and one `.pb.swift` file for each proto file (only with the `swift_messages` option)

**Install**:
```sh
go install github.com/SafetyCulture/s12-proto/protobuf/protoc-gen-cruxclient-go@latest
```

**Usage**:
```sh
protoc \
  -I. \
  --cruxclient-go_out=. \
  path/to/*.proto
```

**Options**: The plugin stops with an error for an option that it does not know (it accepts `paths`), and for a value on an option that takes none, such as `messages_only=false`. Errors that options or proto content cause come back as the response error of the plugin, so protoc prints them after `--cruxclient-go_out:`.

**Option `swift_module`**: Turns on the Swift output. A bare `swift_module` uses the module name `S12Protos`. `swift_module=<Name>` sets the module name. With the option on, each `.djinni.yaml` record gets a `swift:` and a `swiftxx:` block, and the plugin writes `.djinni.swiftxx.h` next to `.djinni.objc.h`. The translator throws `ErrorValue` for a message that has a missing required field, before it serializes the message. With the option off, the output does not change.
```sh
protoc \
  -I. \
  --cruxclient-go_out=swift_module=S12Protos:. \
  path/to/*.proto
```

**Option `swift_messages`**: Writes the Swift messages, one `.pb.swift` file for each proto file in the request. The output is the output of `protoc-gen-swift` 1.38.1, byte for byte, for the same descriptors. It has declarations only. The SwiftProtobuf library is the runtime that encodes and decodes the messages, so the iOS app links the same SwiftProtobuf version, 1.38.1. The option does not accept a value. It is independent of `swift_module`, which writes the Djinni blocks. With the option off, the output does not change.
```sh
protoc \
  -I. \
  --cruxclient-go_out=swift_messages,messages_only,Visibility=Public,FileNaming=PathToUnderscores:. \
  path/to/*.proto
```
The options `Visibility`, `FileNaming`, `EnumGeneration`, `SwiftProtobufModuleName`, `ImplementationOnlyImports`, `UseAccessLevelOnImports`, `ExperimentalHiddenNames` and `experimental_strip_nonfunctional_codegen` have the meaning that they have in `protoc-gen-swift`. A `protoc-gen-swift` option without `swift_messages` is an error. The plugin stops with an error for an option that it does not know, as `protoc-gen-swift` does. It also stops for `ProtoPathModuleMappings`, because all files of a run belong to one Swift module. A proto file with a message set (`message_set_wire_format`) works only with `messages_only`. Without `messages_only`, the plugin also writes the cruxclient files, and those need the runtime descriptors of Go, which refuse a message set. The type names come from the file option `swift_prefix`, or from the proto package if the option is absent. The Crux codegen sets `swift_prefix` from the Crux prefix table (`crux/deps/s12-prefixes.yaml` in mitti-mobile). For a file with an `objc_class_prefix`, the table has the same prefix, so the Swift name of a message (`S12ASSETSAsset`) is the Objective-C name. A file without an `objc_class_prefix` gets the prefix of the table, or the default `S12`. The plugin must get the descriptors with the source info, to write the comments of the proto files. `buf` and `protoc` do this. Proto2, proto3 and edition 2023 files are supported. The plugin stops with an error for a file of a later edition, such as 2024, which `protoc-gen-swift` 1.38.1 accepts.

The message-set restriction also applies when `kotlin_messages` is on. The plugin error text can differ from `protoc-gen-swift`.

The byte-identical upstream output contains four constructs. The oneof guards use `preconditionFailure()`, but they re-match the same immutable value. Split enum switches end with `fatalError()`, but the switches together list every case. Storage classes use `static nonisolated(unsafe) let defaultInstance`, but every setter and `decodeMessage` call `_uniqueStorage()` before a write. Structures with storage use `@unchecked Sendable`, because the storage is copy-on-write. The whitelist has 1196 `preconditionFailure()` calls in 114 files, 186 `static nonisolated(unsafe) let defaultInstance` declarations in 106 files (and 186 uses, `_storage = _StorageClass.defaultInstance`), and 186 `@unchecked Sendable` declarations in 106 files. It has no `fatalError()` call; `large` has one. This exemption applies only while output is byte-identical to pinned `protoc-gen-swift` 1.38.1. The zero-difference golden test proves this.

**Test of `swift_messages`**: `go test ./internal/swift` compares the output with golden files of `protoc-gen-swift` 1.38.1: the 530 files of the Crux whitelist (`internal/swift/testdata/golden`), protos with groups, extensions, message sets, defaults, oneofs and editions for each option of `protoc-gen-swift` (`internal/swift/testdata/kitchen`), an enum and a oneof over the limit of one switch statement (`large`), and the naming and reserved word protos of swift-protobuf (`upstream`). The test lists each file that differs. `internal/swift/testdata/regen.sh` writes the golden files again, and `README.md` in that directory has the versions of the inputs. `regen-control.sh` and the variables `CRUX_SWIFT_CONTROL_IMAGE` and `CRUX_SWIFT_CONTROL_DIR` add the same comparison for the 1490 files of the whole schema without prefixes. `check-off-identity.sh <ref>` shows that the output with the option off is the output of an earlier version.

**Option `kotlin_package`**: Turns on the Kotlin output for the Djinni bindings of the pure Kotlin messages. Use the option `kotlin_messages` for the Kotlin messages. A bare `kotlin_package` uses the root package `com.safetyculture.s12kt`. `kotlin_package=<Root>` sets the root package. With the option on, each `.djinni.yaml` record gets `kotlinTranslator`, `kotlinHeader` and `kotlinTypeSignature` keys in its `jni:` block and a `jniTypename` key in its `kotlin:` block, and the plugin writes `.djinni.kotlin.jni.h`. The Kotlin translator moves a message as serialized bytes between C++ and the Kotlin class, with `toByteArray()` and `parseFrom(ByteArray)`. A parse or serialize failure, a null or wrong-type Kotlin object, and a message with a missing required field throw `std::runtime_error`, which djinni converts to a Java exception. With the option on, each record has `deriving(eq, parcelable)` without `ord`, because a Kotlin message class does not implement `Comparable`. A Djinni record that derives `ord` and has a field of a protobuf type does not generate. With the option off, the output does not change.

**Names in the glue** (with `swift_module` or `kotlin_package`): the translators use the C++ names that protoc writes, so a package or message name that is a C++ keyword gets a trailing `_` (`private` becomes `private_`), and so does a message name that would hide a method of the message class (`Clear`, `New`, `Swap`, `CopyFrom`, `MergeFrom`, `IsInitialized`, `GetDescriptor`, `GetReflection`, `GetMetadata`, `UnsafeArenaSwap`, `default_instance`). The plugin stops with an error for a nested message named `Translator`, for a package with any segment `std` or a message named `std`, with `swift_module` for a package whose first segment is `swift`, and with `kotlin_package` for a package whose first segment is `kotlin` and for a nested message named `JNIInfo`.
```sh
protoc \
  -I. \
  --cruxclient-go_out=kotlin_package:. \
  path/to/*.proto
```

**Option `kotlin_messages`**: Writes pure Kotlin message classes with a wire codec. The classes replace the Java lite classes in Kotlin code. They have no dependency except the Kotlin standard library. A bare `kotlin_messages` uses the root package from `kotlin_package`, or `com.safetyculture.s12kt` if `kotlin_package` is absent. `kotlin_messages=<Root>` sets the root package. When `kotlin_package` is also set, both options must name the same root package, or the plugin stops with an error. Each segment of the root package must be a Kotlin identifier that is not a hard keyword, and the first segment must not contain `_` or be a name that the generated code declares (`reader`, `writer`, `bytes`, `value`, `number`, `name`, `entries`, `other`, `v`, `it`, `unknownFields`, `sections`, `missingRequired`). A message, enum or property named like the first segment of the root gets a suffix, as `kotlin`, `com` and `java` do. With the option off, the output does not change. Only this plugin has the option. The C++ plugin cannot write Kotlin.
```sh
protoc \
  -I. \
  --cruxclient-go_out=kotlin_messages:. \
  path/to/*.proto
```
The plugin writes one `.pb.kt` file for each proto file that has a message or an enum, and one runtime file `<root>/wire/S12Wire.kt` and one keep rules file `<root>/s12kt.pro` for each run. The keep rules stop a shrinker from removing `parseFrom`, `toByteArray` and `getSerializedSize`, which the JNI translator calls by name. The proto package follows the root, with the leading `s12.` removed, as the Java lite package does. The Kotlin classes and the Java lite classes can be in one app, because their packages are different. The plugin must get all files of a run in one request, because it writes the runtime file once. With `buf`, set `strategy: all`.

**Option `messages_only`**: Turns off all cruxclient output in the run: the API, mock and Djinni files, and the files of `swift_module` and `kotlin_package`. A run with `kotlin_messages,messages_only` writes only the `.pb.kt` files, the runtime file and the keep rules file. A run with `swift_messages,messages_only` writes only the `.pb.swift` files. The option does not take a value, and it needs `kotlin_messages` or `swift_messages`: without one the plugin stops with an error. The output of the other options does not change when `messages_only` is absent. The C++ plugin `protoc-gen-cruxclient` is frozen at master. It does not read `messages_only`, `swift_messages` or `kotlin_messages`, and it ignores them without an error. `buf generate` starts the plugin once for each directory by default; set `strategy: all` in the buf template to start it once.

**Rules**:

| Proto | Kotlin |
|-------|--------|
| message | `data class` with `val` parameters and default values. Use the constructor and `copy()`. |
| plain scalar | Non-null, with the proto default |
| `optional` scalar, singular message | Nullable, `null` by default |
| proto2 `required` | Non-null, with no default, so code cannot build a message without it. `parseFrom` throws `InvalidWireException` if no part has a value for it |
| `repeated` | `List`, empty by default |
| `map` | `Map`, empty by default |
| `oneof` | A nullable property of a `sealed class` type, with one subclass for each member |
| enum | `sealed class` with one `object` for each value, `number`, `name`, `entries`, `fromNumber()` and a class `UNRECOGNIZED(number)` |

Each message has `toByteArray()`, `getSerializedSize()` and `companion object { @JvmStatic fun parseFrom(bytes: ByteArray) }`. A field that the code does not know is kept in `unknownFields` and written again. The well-known types (`Timestamp`, `Duration`, `FieldMask`, `Any`, `Struct`, wrappers, `Empty`) are generated like other messages, when you give their files to the plugin. They have data and codec only.

The wire format is the same as the format of Java lite. A proto3 enum is open: a number that the enum does not declare becomes `UNRECOGNIZED(number)` in the property, and the codec writes the number in the same place. A closed enum (proto2, or an edition enum with `enum_type = CLOSED`) does not reject such a number: the codec keeps it in `unknownFields` and writes it again, as Java lite does. `UNRECOGNIZED` has an `internal` constructor. Get it from `fromNumber`, so that `UNRECOGNIZED(-1)` cannot be made for a declared number. The reader stops at a nesting depth of 100 and throws `InvalidWireException`, as Java lite does.

`parseFrom` checks the required fields of a proto2 message once, after it has merged all parts of the message, and throws `InvalidWireException("missing required field <name>")` for the first field that no part has. A message below the top-level message does not throw on its own, because a later part can have the field. A message can have 63 required fields at most. A string field with the feature `utf8_validation = NONE` (proto2 by default) accepts invalid UTF-8 and replaces the bad bytes with U+FFFD, as Java lite does. A proto3 string, an edition string with `utf8_validation = VERIFY`, and every map entry throw `InvalidWireException` for invalid UTF-8.

A parse returns lists and maps that cannot change. A constructor keeps the list or the map that the caller passes. The serialized size is not cached. Encoding recomputes each nested size at each depth, so it costs O(bytes × depth). `toByteArray()` writes the current contents. If a list or a map changes while `toByteArray()` runs, it can throw `StaleSizeException`, an `IllegalStateException`. `toByteArray()` throws `UninitializedMessageException` for a message from `WireCodec.decode` that has a missing required field, as Java lite's `build()` does. `equals` and `hashCode` ignore the missing state. A `copy()` drops the missing state and writes the default value. A map entry with two value messages keeps the last one, and a oneof message member is checked when it is read, also if a later member replaces it, as in Java lite. Four cases differ from Java lite: a `copy()` of a partial message writes the default value instead of throwing; for a message type on a cycle of required message fields, `WireCodec.decode` throws for a missing required field, where Java lite `parsePartialFrom` accepts; the codec filters the unknown numbers of a closed-enum map value once after all parts of the message, where Java lite filters each part; and the codec does not read the Java feature `legacy_closed_enum`, so a proto2 field with a proto3 enum type stays open, where Java lite makes it closed. An extension (`extend`) is not generated. The bytes of an extension field are kept in `unknownFields` and written again. The codec writes an unknown field with the tags, lengths and varints in their shortest form, as Java lite does. A string with an unpaired surrogate is written with `?` in place of the surrogate, where Java lite throws. The codec throws `InvalidWireException`, a `RuntimeException`, for every wire error. A varint of more than ten bytes is a wire error. Java lite accepts an int32 or an int64 varint of more than ten bytes when it reads from a byte array, and refuses it when it reads from a stream. The codec refuses it in both cases. The plugin does not validate the value of `swift_module`.

**Test**: `go test ./...` in `protobuf/protoc-gen-cruxclient-go` runs the golden test and the nullability tests. `test/wire_compat.sh` generates Kotlin and Java lite classes from the same proto files, encodes random messages and compares the bytes in both directions. Set `APISCHEMA` to an APISchema checkout to include `s12.assets.v1.Asset`. Set `ROOTS_FILE` to a list of proto files, relative to `APISCHEMA/protos`, to include more files, such as the whole Crux whitelist.
