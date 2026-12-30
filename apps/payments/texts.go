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
		"script":  "Энэ хуудсанд JavaScript хэрэгтэй.",
		"printed": "Банкны аппаараа QR кодыг уншуулж, дүнгээ бичээд төлнө үү", "print": "Хэвлэх", "mNumber": "Мерчантын дугаар", "mCategory": "Ангилал", "mCity": "Байршил", "mRegister": "Байгууллагын регистр",
		"mWrong": "Ийм мерчант алга", "mWrongWhy": "Бүртгэл нь түдгэлзсэн эсвэл хаяг буруу байна.", "mTrial": "Туршилтын код. Банкны апп үүгээр мөнгө шилжүүлэхгүй.",
		"card": "Картаар төлөх", "cardFee": "Банк картын шимтгэл нэмж авна, 1 500 ₮-өөс ихгүй. Картын мэдээллийг зөвхөн банкны хуудсанд оруулна.",
		"cardTitle": "Картын төлбөр", "cardTrial": "Туршилтын хуудас. Жинхэнэ үед энд банкны хуудас нээгдэнэ. Картын мэдээлэл асуухгүй, мөнгө шилжихгүй.",
		"cardYes": "Банк зөвшөөрсөн болгох", "cardNo": "Татгалзсан болгох",
		"transfer": "Дансаар шилжүүлэх", "transferHow": "Аль ч банкнаас болно. Гүйлгээний утга, дүнг яг ийм бичвэл төлбөр өөрөө танигдана.",
		"account": "Төрийн сангийн данс", "remittance": "Гүйлгээний утга", "amount": "Дүн",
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
		"script":  "This page needs JavaScript.",
		"printed": "Scan the QR code with your bank’s app and type the amount", "print": "Print", "mNumber": "Merchant number", "mCategory": "Category", "mCity": "Place", "mRegister": "Registration number",
		"mWrong": "There is no such merchant", "mWrongWhy": "It is suspended, or the address is wrong.", "mTrial": "A trial code. No bank’s app sends money by it.",
		"card": "Pay by card", "cardFee": "The bank adds a card fee, no more than 1 500 ₮. You give your card's details only at the bank's own page.",
		"cardTitle": "Card payment", "cardTrial": "A trial page. The bank's own page opens here when it is real. No card details are asked for, and no money moves.",
		"cardYes": "Let the bank accept", "cardNo": "Let it refuse",
		"transfer": "Send a transfer", "transferHow": "From any bank. With exactly this description and amount the payment is recognised by itself.",
		"account": "The treasury's account", "remittance": "Description", "amount": "Amount",
		"sayMaking": "Preparing the payment…", "sayWaiting": "Waiting for the payment. This page changes by itself once you have paid.", "sayPaid": "The payment is received",
		"sayCancelled": "The bill was cancelled. There is nothing to pay.", "sayExpired": "The time to pay has ended. Take a new bill from the service's page.",
		"sayBroken": "The payment system does not answer. Trying again…", "sayLost": "The connection was lost. Open the page again. If you have paid, do not pay again.",
	},
}
