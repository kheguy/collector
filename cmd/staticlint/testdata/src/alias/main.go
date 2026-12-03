package main

import process "os"

func main() {
	process.Exit(1) // want "прямой вызов os.Exit в функции main запрещён"
}
