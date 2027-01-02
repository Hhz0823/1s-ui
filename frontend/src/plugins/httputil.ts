import api from './api'
import type { AxiosRequestConfig } from 'axios'
import { i18n } from '@/locales'
import router, { clearAccessCache } from '@/router'
import { push } from 'notivue'

export interface Msg {
  success: boolean
  msg: string
  obj: any | null
}

type RequestOptions = AxiosRequestConfig & { silent?: boolean }

function _handleMsg(msg: any, silent = false): void {
  if (!isMsg(msg)) {
    return
  }
  if(msg.msg){
    if (!msg.success && msg.msg == "Invalid login") {
      clearAccessCache()
      push.error({
        title: i18n.global.t('invalidLogin'),
      })
      logout()
      return
    }
    if (silent) return
    if (msg.success) {
      push.success({
        message: i18n.global.t('success') + ": " + i18n.global.t('actions.' + msg.msg),
      })
    } else {
      push.error({
        title: i18n.global.t('failed'),
        message: msg.obj?.conflict ? i18n.global.t('review.conflict') : msg.msg
      })
    }
  }
}

export const logout = async () => {
  clearAccessCache()
  const response = await HttpUtils.get('api/logout')
  if(response.success){
    router.push('/login')
  }
}

function _respToMsg(resp: any): Msg {
  const data = resp.data
  if (data == null) {
    return { success: true, msg: "", obj: null }
  } else if (isMsg(data)) {
    if (data.hasOwnProperty('success')) {
        return { success: data.success, msg: data.msg, obj: data.obj || null }
    } else {
        return data
    }
  } else {
    return { success: false, msg: `unknown data: ${data}`, obj: null }
  }
}

function isMsg(obj: any): obj is Msg {
  return obj != null && Object.hasOwn(obj,'success') && Object.hasOwn(obj,'msg') && Object.hasOwn(obj, 'obj')
}
  
const HttpUtils = {
  async get(url: string, data: object = {}, { silent, ...options }: RequestOptions = {}): Promise<Msg> {
    let msg: Msg
    try {
        const resp = await api.get(url, { params: data, ...options })
        msg = _respToMsg(resp)
    } catch (e: any) {
        msg = e.response && isMsg(e.response.data) ? _respToMsg(e.response) : { success: false, msg: e.toString(), obj: null }
    }
    _handleMsg(msg, silent)
    return msg
  },
  async post(url: string, data: object | null, { silent, ...options }: RequestOptions = {}): Promise<Msg> {
    let msg: Msg
    try {
        const resp = await api.post(url, data, options)
        msg = _respToMsg(resp)
    } catch (e: any) {
        msg = e.response && isMsg(e.response.data) ? _respToMsg(e.response) : { success: false, msg: e.toString(), obj: null }
    }
    _handleMsg(msg, silent)
    return msg
  },
}

export default HttpUtils
