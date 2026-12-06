import { LANG } from '@/constant'
import { language } from '@/store/settings'
import { createI18n } from 'vue-i18n'
import en from './en'
import { managerMessages } from './manager'
import ru from './ru'
import zh from './zh'
import zhTW from './zh-tw'

export const i18n = createI18n({
  legacy: false,
  locale: language.value,
  fallbackLocale: LANG.EN_US,
  messages: {
    [LANG.EN_US]: { ...en, ...managerMessages.en },
    [LANG.ZH_CN]: { ...zh, ...managerMessages.zh },
    [LANG.ZH_TW]: { ...zhTW, ...managerMessages.en },
    [LANG.RU_RU]: { ...ru, ...managerMessages.en },
  },
})
