package i18n

import (
	"fmt"
	"strings"
)

var translations = map[string]map[string]string{
	"ru": {
		"lang_name":       "Русский",
		"choose_lang":     "Выберите язык / Choose language / اختر اللغة",
		"welcome":         "👋 Добро пожаловать в %s!\n\nПриватный прокси для Telegram, обходящий блокировки.\n\n💡 Чтобы активировать подписку, просто отправьте ваш код:\n<code>XXXX-XXXX-XXXX-XXXX</code>",
		"main_menu":       "Главное меню",
		"btn_redeem":      "🎟 Активировать код",
		"btn_status":      "📊 Моя подписка",
		"btn_configs":     "🌐 Мои подключения",
		"btn_lang":        "🌍 Язык",
		"btn_support":     "💬 Поддержка",
		"btn_reseller":    "💼 Панель реселлера",
		"btn_owner":       "👑 Панель владельца",
		"btn_back":        "◀️ Назад",
		"btn_cancel":      "❌ Отмена",
		"ask_code":        "Отправьте ваш код:\n<code>XXXX-XXXX-XXXX-XXXX</code>\n\n(Или просто отправьте код в любое время — кнопка не нужна.)",
		"code_invalid":    "❌ Код не найден.",
		"code_used":       "❌ Этот код уже использован.",
		"code_inactive":   "❌ Код деактивирован.",
		"code_ok_new":     "✅ Подписка активирована!\n\nПлан: <b>%s</b>\nИстекает: <b>%s</b>",
		"code_ok_extend":  "✅ Подписка продлена!\n\nДобавлено: <b>%s</b>\nНовая дата окончания: <b>%s</b>",
		"no_sub":          "У вас нет активной подписки. Активируйте код, чтобы начать.",
		"sub_status":      "📊 <b>Ваша подписка</b>\n\nПлан: %s\nИстекает: %s\nОсталось: %d дн.",
		"configs_header":  "🌐 <b>Ваши подключения</b>\n\nВыберите способ:",
		"config_mtproto":  "📱 Telegram MTProto (рекомендуется)",
		"config_reality":  "🛡 VLESS Reality (полный VPN)",
		"mtproto_explain": "🔗 <b>MTProto прокси для Telegram</b>\n\nНажмите на любую ссылку — Telegram откроет её автоматически. Если одна не работает, попробуйте другую.\n\n%s",
		"reality_explain": "🛡 <b>VLESS Reality конфигурация</b>\n\nДля приложений: <b>v2rayNG</b> (Android), <b>Hiddify</b> (iOS/Win/Mac), <b>NekoBox</b>.\n\n<code>%s</code>\n\nИли импортируйте через QR-код:",
		"expire_3day":     "⏰ Ваша подписка заканчивается через 3 дня. Свяжитесь с продавцом, чтобы продлить.",
		"expire_1day":     "🚨 Ваша подписка заканчивается через 24 часа.",
		"expired":         "Ваша подписка истекла. Купите новый код у вашего продавца.",
		"banned":          "Вы заблокированы.",
		"reseller_menu":   "💼 <b>Панель реселлера</b>\n\nБаланс:\n• 1 мес: %d (продано %d)\n• 3 мес: %d (продано %d)\n• 6 мес: %d (продано %d)\n• 1 год: %d (продано %d)",
		"btn_gen_code":    "🎟 Сгенерировать код",
		"btn_my_codes":    "📋 Мои коды",
		"btn_balance":     "💰 Баланс",
		"pick_plan":       "Выберите план:",
		"plan_30":         "1 месяц",
		"plan_90":         "3 месяца",
		"plan_180":        "6 месяцев",
		"plan_365":        "1 год",
		"no_balance":      "❌ Недостаточно баланса для этого плана. Свяжитесь с владельцем.",
		"code_generated":  "✅ Код создан:\n\n<code>%s</code>\n\nПлан: <b>%s</b>\nОтправьте этот код покупателю.",
		"my_codes_empty":  "У вас пока нет кодов.",
		"my_codes_header": "📋 <b>Ваши коды (последние %d)</b>\n\n%s",
		"owner_menu":      "👑 <b>Панель владельца</b>",
		"btn_credit":      "💰 Пополнить реселлера",
		"btn_set_role":    "👥 Назначить реселлера",
		"btn_stats":       "📊 Статистика",
		"btn_owner_gen":   "🎟 Создать код (бесплатно)",
		"btn_ban":         "🚫 Заблокировать",
		"btn_rotate":      "🔄 Сменить MTProto",
		"ask_user_id":     "Введите Telegram ID пользователя:",
		"user_not_found":  "Пользователь не найден. Он должен сначала запустить бота /start.",
		"ask_qty":         "Введите количество:",
		"ask_invalid_int": "❌ Введите целое число.",
		"credit_ok":       "✅ Зачислено %d × %s реселлеру %d.",
		"role_set":        "✅ Роль установлена: %s",
		"stats_msg":       "📊 Статистика\n\nПользователей: %d\nРеселлеров: %d\nАктивных подписок: %d\nВсего подписок: %d\nКодов создано: %d\nКодов использовано: %d",
		"secret_rotated":  "✅ MTProto секрет обновлён.",
		"ban_ok":          "✅ Пользователь %d заблокирован.",
		"unban_ok":        "✅ Пользователь %d разблокирован.",
		"ask_ban_id":      "Введите ID для блокировки/разблокировки:",
		"support_msg":     "💬 Связь с поддержкой: %s",
		"cancelled":       "Отменено.",
		"unknown_command": "Не понял. Используйте кнопки меню.",
		"days_word":       "дней",
		"must_subscribe":         "🔒 Чтобы пользоваться ботом, подпишитесь на канал %s.\n\nПосле подписки нажмите «Я подписался».",
		"btn_join_channel":       "📢 Подписаться на канал",
		"btn_check_subscription": "✅ Я подписался",
		"still_not_subscribed":   "Вы ещё не подписались. Подпишитесь и попробуйте снова.",
		"err_internal":           "⚠️ Внутренняя ошибка. Попробуйте позже или свяжитесь с поддержкой.",
		"err_server_full":        "⚠️ Сервер заполнен. Свяжитесь с поддержкой.",
		"err_not_provisioned":    "⚠️ Подписка не настроена. Свяжитесь с поддержкой.",
		"err_bad_secret":         "⚠️ Некорректный формат ключа. Свяжитесь с поддержкой.",
		"sharing_warn1":          "⚠️ <b>Обнаружено совместное использование</b>\n\n%d разных IP за последние 24 часа.\n\nПодписка предназначена для личного пользования. Превышение приведёт к блокировке.",
		"sharing_warn2":          "🚨 <b>Последнее предупреждение</b>\n\nОбнаружено %d разных IP сегодня.\n\nПродолжение приведёт к приостановке аккаунта.",
		"sharing_banned":         "🔴 <b>Подписка приостановлена</b>\n\nВаша подписка приостановлена из-за подозрения на совместное использование. Свяжитесь с продавцом.",
	},
	"en": {
		"lang_name":       "English",
		"choose_lang":     "Выберите язык / Choose language / اختر اللغة",
		"welcome":         "👋 Welcome to %s!\n\nPrivate Telegram proxy that bypasses blocks.\n\n💡 To activate your subscription, just send your code:\n<code>XXXX-XXXX-XXXX-XXXX</code>",
		"main_menu":       "Main menu",
		"btn_redeem":      "🎟 Redeem code",
		"btn_status":      "📊 My subscription",
		"btn_configs":     "🌐 My connections",
		"btn_lang":        "🌍 Language",
		"btn_support":     "💬 Support",
		"btn_reseller":    "💼 Reseller panel",
		"btn_owner":       "👑 Owner panel",
		"btn_back":        "◀️ Back",
		"btn_cancel":      "❌ Cancel",
		"ask_code":        "Send your code:\n<code>XXXX-XXXX-XXXX-XXXX</code>\n\n(Or just send a code anytime — no button needed.)",
		"code_invalid":    "❌ Code not found.",
		"code_used":       "❌ This code has already been used.",
		"code_inactive":   "❌ Code is deactivated.",
		"code_ok_new":     "✅ Subscription activated!\n\nPlan: <b>%s</b>\nExpires: <b>%s</b>",
		"code_ok_extend":  "✅ Subscription extended!\n\nAdded: <b>%s</b>\nNew expiry: <b>%s</b>",
		"no_sub":          "You have no active subscription. Redeem a code to start.",
		"sub_status":      "📊 <b>Your subscription</b>\n\nPlan: %s\nExpires: %s\nRemaining: %d days",
		"configs_header":  "🌐 <b>Your connections</b>\n\nChoose a method:",
		"config_mtproto":  "📱 Telegram MTProto (recommended)",
		"config_reality":  "🛡 VLESS Reality (full VPN)",
		"mtproto_explain": "🔗 <b>MTProto proxy for Telegram</b>\n\nTap any link — Telegram will open automatically. If one doesn't work, try another.\n\n%s",
		"reality_explain": "🛡 <b>VLESS Reality config</b>\n\nApps: <b>v2rayNG</b> (Android), <b>Hiddify</b> (iOS/Win/Mac), <b>NekoBox</b>.\n\n<code>%s</code>\n\nOr scan the QR:",
		"expire_3day":     "⏰ Your subscription expires in 3 days. Contact your seller to renew.",
		"expire_1day":     "🚨 Your subscription expires in 24 hours.",
		"expired":         "Your subscription has expired. Get a new code from your seller.",
		"banned":          "You are banned.",
		"reseller_menu":   "💼 <b>Reseller panel</b>\n\nBalance:\n• 1 mo: %d (sold %d)\n• 3 mo: %d (sold %d)\n• 6 mo: %d (sold %d)\n• 1 yr: %d (sold %d)",
		"btn_gen_code":    "🎟 Generate code",
		"btn_my_codes":    "📋 My codes",
		"btn_balance":     "💰 Balance",
		"pick_plan":       "Pick a plan:",
		"plan_30":         "1 month",
		"plan_90":         "3 months",
		"plan_180":        "6 months",
		"plan_365":        "1 year",
		"no_balance":      "❌ Not enough balance for this plan. Contact the owner.",
		"code_generated":  "✅ Code created:\n\n<code>%s</code>\n\nPlan: <b>%s</b>\nSend this code to your customer.",
		"my_codes_empty":  "You have no codes yet.",
		"my_codes_header": "📋 <b>Your codes (latest %d)</b>\n\n%s",
		"owner_menu":      "👑 <b>Owner panel</b>",
		"btn_credit":      "💰 Credit reseller",
		"btn_set_role":    "👥 Set reseller role",
		"btn_stats":       "📊 Stats",
		"btn_owner_gen":   "🎟 Create code (free)",
		"btn_ban":         "🚫 Ban",
		"btn_rotate":      "🔄 Rotate MTProto",
		"ask_user_id":     "Send the user's Telegram ID:",
		"user_not_found":  "User not found. They must /start the bot first.",
		"ask_qty":         "Enter quantity:",
		"ask_invalid_int": "❌ Enter an integer.",
		"credit_ok":       "✅ Credited %d × %s to reseller %d.",
		"role_set":        "✅ Role set: %s",
		"stats_msg":       "📊 Stats\n\nUsers: %d\nResellers: %d\nActive subs: %d\nTotal subs: %d\nCodes total: %d\nCodes used: %d",
		"secret_rotated":  "✅ MTProto secret rotated.",
		"ban_ok":          "✅ User %d banned.",
		"unban_ok":        "✅ User %d unbanned.",
		"ask_ban_id":      "Send ID to ban/unban:",
		"support_msg":     "💬 Support: %s",
		"cancelled":       "Cancelled.",
		"unknown_command": "Unknown command. Use menu buttons.",
		"days_word":       "days",
		"must_subscribe":         "🔒 To use this bot, please join the channel %s.\n\nAfter joining, tap \"I joined\".",
		"btn_join_channel":       "📢 Join channel",
		"btn_check_subscription": "✅ I joined",
		"still_not_subscribed":   "You haven't joined yet. Subscribe and try again.",
		"err_internal":           "⚠️ Internal error. Please try again or contact support.",
		"err_server_full":        "⚠️ Server capacity full. Please contact support.",
		"err_not_provisioned":    "⚠️ Subscription not provisioned. Contact support.",
		"err_bad_secret":         "⚠️ Bad secret format. Contact support.",
		"sharing_warn1":          "⚠️ <b>Sharing detected</b>\n\n%d distinct IPs in the last 24h.\n\nSubscription is for personal use. Excess will trigger a ban.",
		"sharing_warn2":          "🚨 <b>Final warning</b>\n\nDetected %d distinct IPs today.\n\nContinued sharing will suspend your account.",
		"sharing_banned":         "🔴 <b>Subscription auto-suspended</b>\n\nYour subscription has been suspended for suspected sharing. Contact your seller.",
	},
	"ar": {
		"lang_name":       "العربية",
		"choose_lang":     "Выберите язык / Choose language / اختر اللغة",
		"welcome":         "👋 مرحباً بك في %s!\n\nبروكسي تيليقرام خاص لتجاوز الحجب.\n\n💡 لتفعيل اشتراكك، فقط أرسل كودك:\n<code>XXXX-XXXX-XXXX-XXXX</code>",
		"main_menu":       "القائمة الرئيسية",
		"btn_redeem":      "🎟 تفعيل كود",
		"btn_status":      "📊 اشتراكي",
		"btn_configs":     "🌐 إعداداتي",
		"btn_lang":        "🌍 اللغة",
		"btn_support":     "💬 الدعم",
		"btn_reseller":    "💼 لوحة الموزّع",
		"btn_owner":       "👑 لوحة المالك",
		"btn_back":        "◀️ رجوع",
		"btn_cancel":      "❌ إلغاء",
		"ask_code":        "أرسل كودك:\n<code>XXXX-XXXX-XXXX-XXXX</code>\n\n(أو أرسل الكود مباشرة بأي وقت — ما تحتاج تضغط الزر.)",
		"code_invalid":    "❌ الكود غير موجود.",
		"code_used":       "❌ هذا الكود مستخدم.",
		"code_inactive":   "❌ الكود معطّل.",
		"code_ok_new":     "✅ تم تفعيل الاشتراك!\n\nالخطة: <b>%s</b>\nينتهي في: <b>%s</b>",
		"code_ok_extend":  "✅ تم تمديد الاشتراك!\n\nأضيف: <b>%s</b>\nالانتهاء الجديد: <b>%s</b>",
		"no_sub":          "ما عندك اشتراك نشط. فعّل كود لتبدأ.",
		"sub_status":      "📊 <b>اشتراكك</b>\n\nالخطة: %s\nينتهي: %s\nالمتبقي: %d يوم",
		"configs_header":  "🌐 <b>إعداداتك</b>\n\nاختر طريقة:",
		"config_mtproto":  "📱 MTProto (موصى بها)",
		"config_reality":  "🛡 VLESS Reality (VPN كامل)",
		"mtproto_explain": "🔗 <b>بروكسي MTProto لتيليقرام</b>\n\nاضغط أي رابط ويفتح في تيليقرام. لو واحد ما يشتغل جرّب غيره.\n\n%s",
		"reality_explain": "🛡 <b>إعداد VLESS Reality</b>\n\nالتطبيقات: <b>v2rayNG</b> (أندرويد)، <b>Hiddify</b> (آيفون/وين/ماك).\n\n<code>%s</code>\n\nأو امسح QR:",
		"expire_3day":     "⏰ اشتراكك ينتهي بعد 3 أيام. تواصل مع البائع للتجديد.",
		"expire_1day":     "🚨 اشتراكك ينتهي خلال 24 ساعة.",
		"expired":         "اشتراكك انتهى. اطلب كود جديد من البائع.",
		"banned":          "أنت محظور.",
		"reseller_menu":   "💼 <b>لوحة الموزّع</b>\n\nالرصيد:\n• شهر: %d (مباع %d)\n• 3 شهور: %d (مباع %d)\n• 6 شهور: %d (مباع %d)\n• سنة: %d (مباع %d)",
		"btn_gen_code":    "🎟 توليد كود",
		"btn_my_codes":    "📋 أكوادي",
		"btn_balance":     "💰 الرصيد",
		"pick_plan":       "اختر الخطة:",
		"plan_30":         "شهر",
		"plan_90":         "3 شهور",
		"plan_180":        "6 شهور",
		"plan_365":        "سنة",
		"no_balance":      "❌ ما عندك رصيد كافي. تواصل مع المالك.",
		"code_generated":  "✅ تم إنشاء الكود:\n\n<code>%s</code>\n\nالخطة: <b>%s</b>\nأرسله للزبون.",
		"my_codes_empty":  "ما عندك أكواد لسا.",
		"my_codes_header": "📋 <b>أكوادك (آخر %d)</b>\n\n%s",
		"owner_menu":      "👑 <b>لوحة المالك</b>",
		"btn_credit":      "💰 شحن موزّع",
		"btn_set_role":    "👥 ترقية لموزّع",
		"btn_stats":       "📊 الإحصائيات",
		"btn_owner_gen":   "🎟 توليد كود (مجاني)",
		"btn_ban":         "🚫 حظر",
		"btn_rotate":      "🔄 تبديل MTProto",
		"ask_user_id":     "أرسل Telegram ID للمستخدم:",
		"user_not_found":  "المستخدم غير موجود. لازم يضغط /start أولاً.",
		"ask_qty":         "أرسل الكمية:",
		"ask_invalid_int": "❌ أرسل رقم صحيح.",
		"credit_ok":       "✅ شحنت %d × %s للموزّع %d.",
		"role_set":        "✅ الدور: %s",
		"stats_msg":       "📊 إحصائيات\n\nالمستخدمين: %d\nالموزّعين: %d\nاشتراكات نشطة: %d\nإجمالي الاشتراكات: %d\nأكواد كلية: %d\nأكواد مستخدمة: %d",
		"secret_rotated":  "✅ تم تبديل سر MTProto.",
		"ban_ok":          "✅ تم حظر %d.",
		"unban_ok":        "✅ تم فك حظر %d.",
		"ask_ban_id":      "أرسل ID للحظر/فك الحظر:",
		"support_msg":     "💬 الدعم: %s",
		"cancelled":       "تم الإلغاء.",
		"unknown_command": "غير مفهوم. استخدم أزرار القائمة.",
		"days_word":       "يوم",
		"err_internal":           "⚠️ خطأ داخلي. حاول مرة أخرى أو تواصل مع الدعم.",
		"err_server_full":        "⚠️ السيرفر ممتلئ. تواصل مع الدعم.",
		"err_not_provisioned":    "⚠️ الاشتراك غير مهيأ. تواصل مع الدعم.",
		"err_bad_secret":         "⚠️ صيغة المفتاح غير صحيحة. تواصل مع الدعم.",
		"sharing_warn1":          "⚠️ <b>تم اكتشاف مشاركة</b>\n\n%d عناوين IP مختلفة خلال آخر 24 ساعة.\n\nالاشتراك للاستخدام الشخصي. التجاوز يؤدي للحظر.",
		"sharing_warn2":          "🚨 <b>تحذير أخير</b>\n\nتم اكتشاف %d عناوين IP اليوم.\n\nالاستمرار يؤدي لإيقاف الحساب تلقائياً.",
		"sharing_banned":         "🔴 <b>تم إيقاف الاشتراك تلقائياً</b>\n\nتم إيقاف اشتراكك بسبب الاشتباه في المشاركة. تواصل مع البائع.",
	},
}

// T returns the translation for key in lang, falling back to ru/en/key.
func T(lang, key string) string {
	if m, ok := translations[lang]; ok {
		if v, ok := m[key]; ok {
			return v
		}
	}
	if m, ok := translations["ru"]; ok {
		if v, ok := m[key]; ok {
			return v
		}
	}
	return key
}

// F applies fmt.Sprintf to T(lang,key) with args.
func F(lang, key string, args ...any) string {
	return fmt.Sprintf(T(lang, key), args...)
}

// PlanLabel returns translated plan name.
func PlanLabel(lang string, days int) string {
	return T(lang, fmt.Sprintf("plan_%d", days))
}

// AvailableLangs in display order.
var AvailableLangs = []string{"ru", "en", "ar"}

// LangName returns the native name.
func LangName(lang string) string {
	return T(lang, "lang_name")
}

// NormalizeLang picks the closest supported lang from a Telegram lang code.
func NormalizeLang(tgLang string) string {
	tgLang = strings.ToLower(strings.TrimSpace(tgLang))
	if strings.HasPrefix(tgLang, "ru") {
		return "ru"
	}
	if strings.HasPrefix(tgLang, "ar") {
		return "ar"
	}
	if strings.HasPrefix(tgLang, "en") {
		return "en"
	}
	return "ru"
}
