// Package native is the raw boundary of maa-go: the C ABI function table,
// fixed-width argument types, C strings, platform loaders and the callback
// trampoline.
//
// The package exposes no borrowed memory: callbacks and public callers copy
// native output before using it. The public package owns lifecycle, input
// validation and error semantics and is the only consumer of this package.
package native
