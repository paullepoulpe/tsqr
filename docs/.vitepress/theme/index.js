import DefaultTheme from 'vitepress/theme'
import './style.css'
import { onContentUpdated } from 'vitepress'

// All language groups use the same two labels. Keep the reader's choice across pages.
function selectLanguage(language) {
  for (const group of document.querySelectorAll('.vp-code-group')) {
    const tabs = [...group.querySelectorAll('.tabs label')]
    const index = tabs.findIndex(label => label.textContent.trim() === language)
    if (index < 0) continue
    tabs[index].control.checked = true
    Array.from(group.querySelector('.blocks').children).forEach((block, i) =>
      block.classList.toggle('active', i === index))
  }
}

export default {
  extends: DefaultTheme,
  setup() {
    onContentUpdated(() => selectLanguage(localStorage.getItem('tsqr-language')))
  },
  enhanceApp() {
    if (import.meta.env.SSR) return
    document.addEventListener('change', event => {
      if (!event.target.matches('.vp-code-group input')) return
      const language = event.target.labels[0].textContent.trim()
      localStorage.setItem('tsqr-language', language)
      selectLanguage(language)
    })
  }
}
