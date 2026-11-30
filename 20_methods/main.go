package main //声明当前文件属于main包.

import "fmt" //导入Go标准库中的fmt包，Println是fmt包的功能，可以把内容打印出来，并在末尾换行

// 定义矩形结构体
type rect struct { //声明一个名为rect的结构体类型
	width, height int
}

// 1 这里的area是一个拥有*rect类型接收器（receiver）的方法

/*
func            声明函数或方法
(r *rect)       声明接收器：名字是r，类型是*rect
area            方法名,表示计算面积
()              没有额外的普通参数
int             返回值类型是整数
{               方法体开始
}               方法体结束
*/
func (r *rect) area() int {
	return r.width * r.height
}

func (r rect) perim() int {
	return 2*r.width + 2*r.height

}

/*
metohds:方法
Go 支持为结构体类型定义方法(methods)
*/
func main() {

	//2 调用上面为结构体定义的两个方法
	r := rect{width: 10, height: 5}

	fmt.Println("area:", r.area())
	fmt.Println("perim:", r.perim())

	//3 调用方法时，GO会自动处理值和指针之间的转换。想要避免在调用方法时产生一个拷贝.
	//  或者想让方法可以修改接受结构体的值，你都可以使用指针来调用方法。

	//取得矩形的地址
	rp := &r
	fmt.Println("rp:", rp)            //rp: &{10 5}
	fmt.Println("area:", rp.area())   //area: 50
	fmt.Println("perim:", rp.perim()) //perim: 30

}
