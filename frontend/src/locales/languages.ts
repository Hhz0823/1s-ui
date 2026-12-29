export const normalizeLocale = (value: string | null | undefined) => {
  switch ((value || '').toLowerCase()) {
    case 'zhcn':
    case 'zh-cn':
    case 'zh_hans':
    case 'zh-hans':
    case 'zhhans':
      return 'zhHans'
    case 'zhtw':
    case 'zh-tw':
    case 'zh_hant':
    case 'zh-hant':
    case 'zhhant':
      return 'zhHant'
    case 'en':
    case 'fa':
    case 'vi':
    case 'ru':
      return (value || '').toLowerCase()
    default:
      return 'zhHans'
  }
}

export const languages = [
  { title: 'English', value: 'en' },
  { title: 'فارسی', value: 'fa' },
  { title: 'Tiếng Việt', value: 'vi' },
  { title: '简体中文', value: 'zhHans' },
  { title: '繁體中文', value: 'zhHant' },
  { title: 'Русский', value: 'ru' },
]
