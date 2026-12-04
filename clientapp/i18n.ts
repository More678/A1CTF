import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import Backend from 'i18next-http-backend';
import LanguageDetector from 'i18next-browser-languagedetector';

// vite.config.ts 中 define 注入的构建标识
declare const __BUILD_ID__: string;

i18n
  .use(Backend)
  .use(LanguageDetector)
  .use(initReactI18next)
  // @ts-ignore - i18next类型定义不完整
  .init({
    ns: ['common'],
    defaultNS: 'common',
    supportedLngs: ['en', 'zh'],
    fallbackLng: 'en',

    detection: {
      order: ['path', 'localStorage', 'navigator'],
      lookupFromPathIndex: 0,
      caches: ['localStorage'],
      lookupLocalStorage: "i18next"
    },

    backend: {
      // 语言文件地址固定不变，带上构建标识，升级后不会继续用浏览器缓存里的旧翻译
      loadPath: `/locales/{{lng}}/{{ns}}.json?v=${__BUILD_ID__}`,
    },

    interpolation: {
      escapeValue: false,
    }
  });

export default i18n;