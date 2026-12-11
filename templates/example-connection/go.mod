module github.com/playnux/sdk-examples/connection-example

go 1.26.0

require github.com/playnux/core v0.0.0

// This relative path works inside the Playnux-Project checkout. When you copy
// the example, point it at the Playnux/core folder you build against.
replace github.com/playnux/core => ../../../Playnux/core
