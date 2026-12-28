package main

// texts are the words of the page. Its script reads the ones that start with
// "say" from the page itself.
var texts = map[string]map[string]string{
	"mn": {
		"other": "English", "otherLang": "en",
		"title": "Төлбөр төлөх", "to": "Хүлээн авагч", "for": "Юуны төлбөр", "number": "Нэхэмжлэхийн дугаар", "until": "Төлөх хугацаа",
		"wrong": "Ийм нэхэмжлэх алга", "wrongWhy": "Холбоос бүтэн эсэхийг шалгаарай, эсвэл үйлчилгээнийхээ хуудаснаас дахин нээнэ үү.",
		"scan": "Банкны аппаараа QR кодыг уншуулна уу", "banks": "Утсан дээрээ бол банкаа сонгоно уу",
		"bank":      "Банкны апп, салбар дээрээ нэхэмжлэхийн дугаараар төлнө үү.",
		"simulated": "Туршилтын төлбөр. Жинхэнэ мөнгө шилжихгүй.", "press": "Төлсөн болгох", "back": "Үйлчилгээ рүү буцах",
		"script":    "Энэ хуудсанд JavaScript хэрэгтэй.",
		"sayMaking": "Төлбөр бэлтгэж байна…", "sayWaiting": "Төлбөрийг хүлээж байна. Төлсний дараа энэ хуудас өөрөө шинэчлэгдэнэ.", "sayPaid": "Төлбөр төлөгдлөө",
		"sayCancelled": "Нэхэмжлэхийг цуцалсан байна. Төлөх шаардлагагүй.", "sayExpired": "Төлөх хугацаа дууссан. Үйлчилгээнийхээ хуудаснаас шинэ нэхэмжлэх авна уу.",
		"sayBroken": "Төлбөрийн систем хариу өгөхгүй байна. Дахин оролдож байна…", "sayLost": "Холболт тасарлаа. Хуудсаа дахин нээнэ үү. Төлсөн бол дахин төлөх хэрэггүй.",
	},
	"en": {
		"other": "Монгол", "otherLang": "mn",
		"title": "Payment", "to": "Paid to", "for": "For", "number": "Bill number", "until": "To be paid by",
		"wrong": "There is no such bill", "wrongWhy": "Check that the link is whole, or open it again from the service's page.",
		"scan": "Scan the QR code with your bank's app", "banks": "On your phone, choose your bank",
		"bank":      "Pay in your bank's app or at a branch, by the bill number.",
		"simulated": "A trial payment. No real money moves.", "press": "Mark as paid", "back": "Back to the service",
		"script":    "This page needs JavaScript.",
		"sayMaking": "Preparing the payment…", "sayWaiting": "Waiting for the payment. This page changes by itself once you have paid.", "sayPaid": "The payment is received",
		"sayCancelled": "The bill was cancelled. There is nothing to pay.", "sayExpired": "The time to pay has ended. Take a new bill from the service's page.",
		"sayBroken": "The payment system does not answer. Trying again…", "sayLost": "The connection was lost. Open the page again. If you have paid, do not pay again.",
	},
}
