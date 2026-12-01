package main

import (
	"fmt"
	"math"
)

// 1 这是一个几何体的基本接口
type geometry interface { //geometry:几何
	area() float64  //area:面积
	perim() float64 //perim:周长
}

// 2 在这个例子中，我们将为 rect 和 circle 实现该接口。
type rect struct { //rect:矩形
	width, height float64
}

type circle struct { //circle:圆形
	radius float64 //radius:半径
}

// 3 要在 Go 中实现一个接口，我们只需要实现接口中的所有方法。 这里我们为 rect 实现了 geometry 接口。
func (r rect) area() float64 {
	return r.width * r.height
}

func (r rect) perim() float64 {
	return 2*r.width + 2*r.height
}

// 4 circle 的实现。
func (c circle) area() float64 {
	return math.Pi * c.radius * c.radius
}

func (c circle) perim() float64 {
	return 2 * math.Pi * c.radius
}

// 5 如果一个变量实现了某个接口，我们就可以调用指定接口中的方法。
//
//	这儿有一个通用的 measure 函数，我们可以通过它来使用所有的 geometry。
func measure(g geometry) {
	fmt.Println(g)         //打印结构体的值
	fmt.Println(g.area())  //打印面积
	fmt.Println(g.perim()) //打印周长
}

// 方法签名的集合叫做：_接口(Interfaces)_。
func main() {
	//6 结构体类型 circle 和 rect 都实现了 geometry 接口，
	//  所以我们可以将其实例作为 measure 的参数。
	r := rect{width: 3, height: 4}
	c := circle{radius: 5}

	//7 结构体类型 circle 和 rect 都实现了 geometry 接口， 所以我们可以将其实例作为 measure 的参数。
	measure(r)
	measure(c)
}
