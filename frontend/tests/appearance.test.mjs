import test from 'node:test'
import assert from 'node:assert/strict'

test('new profiles follow system appearance; explicit theme and radius choices persist', async()=>{
  const saved=new Map()
  globalThis.localStorage={getItem:k=>saved.get(k)??null,setItem:(k,v)=>saved.set(k,v),removeItem:k=>saved.delete(k)}
  const os={matches:false}
  globalThis.window={matchMedia:()=>os}
  const {appearance,resolveTheme,setAppearance,themeChoices}=await import('../src/plugins/themes.ts')
  assert.equal(appearance.theme,'system')
  assert.equal(resolveTheme(),'ops')
  os.matches=true
  assert.equal(resolveTheme(),'opsDark')
  assert.ok(themeChoices.some(choice => choice.value === 'orbit' && choice.dark))
  setAppearance('theme','orbit')
  assert.equal(resolveTheme(),'orbit')
  assert.equal(saved.get('theme'),'orbit')
  setAppearance('theme','ops')
  assert.equal(resolveTheme(),'ops')
  assert.equal(saved.get('theme'),'ops')
  setAppearance('theme','system')
  setAppearance('themeDark','nord')
  assert.equal(resolveTheme(),'nord')
  setAppearance('radius','sharp')
  assert.equal(saved.get('uiRadius'),'sharp')
})
