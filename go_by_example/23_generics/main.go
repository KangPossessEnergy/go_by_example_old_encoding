package main //声明当前文件属于main包，运行go可执行程序时，会从这个包里的main()函数开始执行。

// 1 作为泛型函数的示例，MapKeys 接受任意类型的Map并返回其Key的切片。
//
//	这个函数有2个类型参数 - K 和 V； K 是 comparable 类型，也就是说我们可以通过 == 和 != 操作符对这个类型的值进行比较。
//	这是Go中Map的Key所必须的。 V 是 any 类型，意味着它不受任何限制 (any 是 interface{} 的别名类型)

/*
MapKeys：把一个map里的所有键取出来，放进一个切片里返回。比如传入 map[string]int{"苹果": 3, "香蕉": 5}，得到的切片里有 "苹果" 和 "香蕉"，顺序不保证。值 3 和 5 不会放进切片。
K comparable：K代表键的类型
V any：V代表值的类型，可以是任何类型
m map[K]V：参数m是一个map，键的类型是K，值的类型是V
[]K：返回一个切片，元素类型和键的类型相同

@param m 要提取键的map
@return 包含所有键的切片,顺序不固定
*/
func MapKeys[K comparable, V any](m map[K]V) []K {
	r := make([]K, 0, len(m)) //创建空切片，长度为0，容量为len(m)
	for k := range m {        //遍历map，每次取出一个键k
		r = append(r, k) //把k追加到切片末尾
	}
	return r //返回收集好的所有键
}

// 2 作为泛型类型的eg,List是一个具有任意类型值的单链表

/*
List：表示一条链表。
element：表示链表中的一个节点。
head：指向链表的第一个节点。
tail：指向链表的最后一个节点。
next：指向下一个节点。
value：存储当前节点的数据。
*/
type List[T any] struct {
	head, tail *element[T]
}
type element[T any] struct {
	next  *element[T]
	value T
}

// 3 我们可以像在常规类型上一样定义泛型类型的方法 但我们必须保留类型参数。 这个类型是 List[T]，而不是 List
func (list *List[T]) Push(v T) {
	if list.tail == nil {
		list.head = &element[T]{value: v}
		list.tail = list.head
	} else {
		list.tail.next = &element[T]{value: v}
		list.tail = list.tail.next
	}
}

func (list *List[T]) GetAll() []T {
	var elems []T
	for e := list.head; e != nil; e = e.next {
		elems = append(elems, e.value)
	}
	return elems
}

// generics 泛型。从1.18版本开始，Go添加了对泛型的支持，也即类型参数。
func main() {

}
