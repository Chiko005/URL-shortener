package main

import(
	"fmt"
	"encoding/json/v2"
)

func main(){
	bolb, _ := json.Marshal(true);
	fmt.Println(bolb)

	slb := []string {"apple", "peach", "pear"}
	sld, _ := json.Marshal(slb)
	fmt.Println(sld)
}
