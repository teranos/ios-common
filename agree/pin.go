//go:build pin

// 「[Opus 5.5] Package agree holds examples/rns to proto/rns. It is a module of its own, so」
// 「[Opus 5.5] what speaks the contract takes no protobuf with it. pin.go keeps the」
// 「[Opus 5.5] sacred-error whose error.proto the answers carry.」
package agree

import _ "github.com/teranos/sacred-error"
