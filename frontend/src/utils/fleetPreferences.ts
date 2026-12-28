import {ref,watch} from 'vue'
import {fleetOptions, monitorGridColumns,type FleetOptions} from './monitor'
export type FleetPreferences={
  limits:FleetOptions
  visible:Record<string,boolean>
  columns:number
}
export function useFleetPreferences(){
  const read=(key:string)=>{
    try{return JSON.parse(localStorage.getItem(key)||'null')}catch{return null}
  }
  const visible=read('monitorStatVisible')
  const prefs=ref<FleetPreferences>({
    limits:fleetOptions(read('monitorThresholds')),
    visible:visible && typeof visible==='object' && !Array.isArray(visible)?visible:{},
    columns:monitorGridColumns(read('monitorGridColumns')),
  })
  watch(prefs,p=>{
    try{
      localStorage.setItem('monitorStatVisible',JSON.stringify(p.visible))
      localStorage.setItem('monitorThresholds',JSON.stringify(p.limits))
      localStorage.setItem('monitorGridColumns',String(p.columns))
    }catch{ /* preferences still work in memory */ }
  })
  return prefs
}
