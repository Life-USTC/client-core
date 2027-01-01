// Command semester prints the current term from the public Life@USTC catalog.
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	life "github.com/Life-USTC/client-core"
)

func main() {
	client, err := life.NewClient(life.Options{BaseURL: "https://life-ustc.tiankaima.dev"})
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	term, err := client.Catalog.CurrentSemester(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(term.NameCn)
}
