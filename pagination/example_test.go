package pagination_test

import (
	"fmt"

	"github.com/Life-USTC/client-core/pagination"
)

func ExampleProgress() {
	progress := pagination.NewProgress(1)
	// Advance only after accepting a page. A failed request can retry page 2.
	progress = progress.AfterPage(20, true)
	fmt.Println(progress.ReceivedCount(), progress.NextPage())

	progress = progress.AfterPage(3, false)
	fmt.Println(progress.ReceivedCount(), progress.NextPage())
	// Output:
	// 20 2
	// 23 0
}
