package seed

type legalDemoCopy struct {
	Title          string
	Excerpt        string
	Body           string
	SEODescription string
}

var legalDemoCopies = map[string]map[string]legalDemoCopy{
	"privacy": {
		"th": {
			Title:          "ประกาศความเป็นส่วนตัว (ตัวอย่าง)",
			Excerpt:        "เนื้อหาตัวอย่างสำหรับทดสอบหน้าเอกสารความเป็นส่วนตัว",
			Body:           "ประกาศความเป็นส่วนตัวตัวอย่างสำหรับการพัฒนา โปรดแทนที่ด้วยนโยบายที่ได้รับอนุมัติก่อนนำระบบไปใช้งานจริง",
			SEODescription: "ประกาศความเป็นส่วนตัวตัวอย่างสำหรับสภาพแวดล้อมพัฒนา",
		},
		"en": {
			Title:          "Privacy notice (demo)",
			Excerpt:        "A development fixture for the privacy notice page.",
			Body:           "This is a demo privacy notice for development. Replace it with your approved privacy policy before using the site with real visitors.",
			SEODescription: "Development demo privacy notice. Replace this placeholder before production use.",
		},
		"ar": {
			Title:          "إشعار الخصوصية (تجريبي)",
			Excerpt:        "محتوى تجريبي لاختبار صفحة إشعار الخصوصية.",
			Body:           "هذا إشعار خصوصية تجريبي لبيئة التطوير. استبدله بسياسة الخصوصية المعتمدة قبل استخدام الموقع مع زوار حقيقيين.",
			SEODescription: "إشعار خصوصية تجريبي لبيئة التطوير. استبدل هذا النص قبل الاستخدام الفعلي.",
		},
	},
	"terms": {
		"th": {
			Title:          "ข้อกำหนดการใช้งาน (ตัวอย่าง)",
			Excerpt:        "เนื้อหาตัวอย่างสำหรับทดสอบหน้าข้อกำหนดการใช้งาน",
			Body:           "ข้อกำหนดการใช้งานตัวอย่างสำหรับการพัฒนา โปรดแทนที่ด้วยข้อกำหนดที่ได้รับอนุมัติก่อนนำระบบไปใช้งานจริง",
			SEODescription: "ข้อกำหนดการใช้งานตัวอย่างสำหรับสภาพแวดล้อมพัฒนา",
		},
		"en": {
			Title:          "Terms of use (demo)",
			Excerpt:        "A development fixture for the terms of use page.",
			Body:           "These are demo terms of use for development. Replace them with your approved terms before using the site with real visitors.",
			SEODescription: "Development demo terms of use. Replace this placeholder before production use.",
		},
		"ar": {
			Title:          "شروط الاستخدام (تجريبية)",
			Excerpt:        "محتوى تجريبي لاختبار صفحة شروط الاستخدام.",
			Body:           "هذه شروط استخدام تجريبية لبيئة التطوير. استبدلها بالشروط المعتمدة قبل استخدام الموقع مع زوار حقيقيين.",
			SEODescription: "شروط استخدام تجريبية لبيئة التطوير. استبدل هذا النص قبل الاستخدام الفعلي.",
		},
	},
}

func localizedLegalCopy(key, locale string) (legalDemoCopy, bool) {
	translations, ok := legalDemoCopies[key]
	if !ok {
		return legalDemoCopy{}, false
	}
	copy, ok := translations[locale]
	return copy, ok
}
