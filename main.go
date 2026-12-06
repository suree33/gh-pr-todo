package main

import "os"

func main() { // coverage-ignore: os.Exit ends the test binary; execute is tested directly
	os.Exit(execute(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
