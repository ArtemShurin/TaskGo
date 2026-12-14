// Run the actual Code.gs with in-memory cells and a real local HTTP server.
import { readFileSync } from 'node:fs'
import { execFileSync } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import vm from 'node:vm'
import assert from 'node:assert/strict'

function sheet(name, rows) {
  return {
    append: row=>rows.push(row),
    getName: () => name, getLastRow: () => 5 + rows.length, getMaxRows: () => 105,
    getRange(row, col) {
      const key = col ? row+':'+col : row
      return {
        getValue: () => this[key] ?? (/^B\d+$/.test(key) ? rows[Number(key.slice(1))-6][0] : ''),
        getDisplayValue: () => this['display:'+key],
        setValue: value => this[key]=value,
        getValues: () => [rows[row-6]], setValues: values => this[key]=values,
        clearContent: () => delete this[key], setNumberFormat() {}
      }
    }
  }
}

const report = sheet('Отчёт',[])
report.C5=new Date('2026-02-28T21:00:00Z')
report['display:C5']='2026-03-01'
report.E5=new Date('2026-03-30T21:00:00Z')
report['display:E5']='31.03.2026'
const sheets = {
  'Отчёт':report,
  'Бюджеты':sheet('Бюджеты',[['еда',1000],['транспорт',600]]),
  'Расходы':sheet('Расходы',[
    [new Date('2026-02-28T21:00:00Z'),'еда','Обед',450],
    [46083,'еда','Кофе',150],
    ['2.3.2026','транспорт','Метро',120]
  ])
}
let props
const app = {
  PropertiesService:{getUserProperties:()=>({getProperties:()=>props,setProperties:v=>props=v})},
  SpreadsheetApp:{getActive:()=>({getSheetByName:n=>sheets[n]}),flush(){}},
  LockService:{getDocumentLock:()=>({waitLock(){},releaseLock(){}})},
  UrlFetchApp:{fetch(url,options){
    // UrlFetchApp is synchronous. Keep credentials off the command line.
    const input=JSON.stringify({path:new URL(url).pathname+new URL(url).search,options})
    const output=execFileSync(process.execPath,['--input-type=module','-e',`
      import {readFileSync} from 'node:fs'
      const {path,options}=JSON.parse(readFileSync(0,'utf8'))
      const response=await fetch((process.env.BASE_URL || 'http://127.0.0.1:8080')+path,{
        method:options.method, headers:{...options.headers,'Content-Type':'application/json'},
        body:options.payload,signal:AbortSignal.timeout(6000)
      })
      console.log(JSON.stringify([response.status,await response.text()]))
    `],{input,encoding:'utf8'})
    const [status,body]=JSON.parse(output)
    return {getResponseCode:()=>status,getContentText:()=>body}
  }}
}
vm.runInNewContext(readFileSync(new URL('../sheets/Code.gs',import.meta.url),'utf8'),app)
app.Utilities={getUuid:randomUUID}
app.SpreadsheetApp.getUi=()=>({
  Button:{OK:'ok'},ButtonSet:{OK_CANCEL:'ok_cancel'},
  prompt:()=>({getSelectedButton:()=>'ok',getResponseText:()=>'https://demo.invalid'}),
  alert() {}
})
for (const value of ['','31.02.2026','2026-02-29',NaN]) {
  assert.throws(()=>app.date_(value,'Расходы!B6'),/Расходы!B6/)
}
assert.equal(app.date_('2024-02-29'),'2024-02-29')
sheets['Расходы']['display:B6']='2026-03-01'
sheets['Расходы']['6:6']='Ошибка: Недопустимый аргумент: timeZone. Требуемый тип: String'
assert.equal(app.sheetDate_(sheets['Расходы'],'B6'),'2026-03-01')
assert.equal(app.sheetDate_(report,'E5'),'2026-03-31')
app.connectDemo()
app.syncAll()
app.syncAll() // Previously sent rows must be skipped.
assert.equal(report.C6,720)
assert.deepEqual(JSON.parse(JSON.stringify(report['10:2'])).sort(),[['еда',600,1000,0.6],['транспорт',120,600,0.2]])
console.table(report['10:2'])
console.log(report.B7,report.C6,'₽')
// March has 400 left for food. A 401 expense must not change the report.
sheets['Расходы'].append(['2026-03-03','еда','Ужин',401])
assert.throws(()=>app.syncAll(),/budget exceeded/)
assert.equal(sheets['Расходы']['9:6'],'Отклонено: превышен бюджет')
app.refreshReport()
assert.equal(report.C6,720)
assert.equal(app.api_('/api/transactions').length,3)
console.log('PASS: 401 ₽ rejected, 3 transactions, total 720 ₽')
