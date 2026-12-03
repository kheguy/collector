package main

import (
	"log"
	"os"
)

type commands struct {
	Exit func(int)
}

func main() {
	os.Exit(1) // want "прямой вызов os.Exit в функции main запрещён"
	if false {
		os.Exit(2) // want "прямой вызов os.Exit в функции main запрещён"
	}
	defer os.Exit(3) // want "прямой вызов os.Exit в функции main запрещён"
	go os.Exit(4)    // want "прямой вызов os.Exit в функции main запрещён"
	(os.Exit)(5)     // want "прямой вызов os.Exit в функции main запрещён"

	stop := os.Exit
	stop(0)
	func() { os.Exit(0) }() // want "прямой вызов os.Exit в функции main запрещён"
	log.Fatal("error")
	{
		os := commands{Exit: func(int) {}}
		os.Exit(0)
	}
}

func helper() {
	os.Exit(0)
}

func (commands) main() {
	os.Exit(0)
}
