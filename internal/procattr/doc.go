// Package procattr centralises child-process spawn attributes so git
// commands and local task runs behave identically in the GUI build:
// no console windows on Windows, clean stdio inheritance elsewhere.
package procattr
