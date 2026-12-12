package models_test

import (
	"fmt"

	"github.com/craigh33/cairn/pkg/models"
)

func ExampleScope_Validate() {
	scope := models.Scope{Project: "example", Directory: "services/api"}
	fmt.Println(scope.Validate())
	scope.Directory = "../other"
	fmt.Println(scope.Validate())
	// Output:
	// <nil>
	// invalid project scope
}
