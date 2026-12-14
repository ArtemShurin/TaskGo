import assert from 'node:assert/strict'
import {randomUUID} from 'node:crypto'

const base = process.env.BASE_URL || 'http://127.0.0.1:8080'
let token = ''
async function request(path, status = 200, body, headers = {}) {
  const csv = typeof body === 'string'
  const response = await fetch(base + path, {
    method: body === undefined ? 'GET' : 'POST',
    headers: {'Content-Type': csv ? 'text/csv' : 'application/json',
      Authorization: 'Bearer ' + token, ...headers},
    body: csv ? body : JSON.stringify(body), signal: AbortSignal.timeout(6000)
  })
  assert.equal(response.status, status, path + ' returned ' + response.status)
  if (path.endsWith('export.csv')) return response.text()
  const data = await response.json()
  if (status >= 400) assert.ok(data.error)
  return data
}
const account = () => ({email: randomUUID()+'@example.org',password:randomUUID()})
const person = account()
const register = '/api/auth/register', login = '/api/auth/login'
const budgets = '/api/budgets', tx = '/api/transactions'
const report = '/api/reports/summary?from=2026-03-01&to=2026-03-31'
assert.equal(await request('/ping'), 'pong')
await request(tx,401)
await request(register,400,{...person,password:'123'})
await request(register,201,person)
await request(register,409,person)
await request(login,401,{...person,password:randomUUID()})
token = (await request(login,200,person)).access_token
const first = token
const category = 'еда'
const item = {category,amount:600,description:'обед, чай',date:'2026-03-31'}
await request(budgets,400,{category,limit:0})
for(const limit of [800,1000]) await request(budgets,201,{category,limit})
assert.deepEqual(await request(budgets),[{category,limit:1000,period:'month'}])
await request(tx,400,{...item,date:'2026-02-29'})
await request(tx,201,item)
await request(tx,409,item)
await request(tx,409,{...item,category:category+' '})
await request(tx,400,{...item,date:'0000-01-01'})
await request(tx,400,{...item,amount:1.000000001})
await request(tx,400,{...item,description:'x'.repeat(2049)})
await request(tx,201,{...item,date:'2026-04-01'})
assert.equal((await request(tx)).length,2)
await request(report.replace('03-31','02-01'),400)
const summary = await request(report)
assert.equal(summary.total,600)
assert.equal(summary.by_category[0].budget_percent,60)
assert.deepEqual(await request(report),summary)
assert.equal((await request(report.replace('03-31','04-01'))).by_category[0].budget_limit,2000)
token = (await request(register,201,account())).access_token
for(const path of [tx,budgets]) assert.deepEqual(await request(path,200,undefined,{'x-user-id':'1'}),[])
assert.equal((await request(report)).total,0)
await request(tx,201,{...item,amount:5000})
token = first
assert.deepEqual(await request(report),summary)
const bulk = await request(tx+'/bulk?workers=8',200,Array(15).fill({...item,amount:100}))
assert.deepEqual([bulk.accepted,bulk.rejected],[4,11])
assert.equal((await request(report)).total,1000)
await request(tx+'/import.csv',400,'invalid')
const csv = await request(tx+'/import.csv',200,'\uFEFFamount;category;description;date\n120,50;метро;=1+2;2026-03-01\n-1;метро;;2026-03-02')
assert.deepEqual([csv.accepted,csv.rejected,csv.errors[0].index],[1,1,1])
const output = await request(tx+'/export.csv')
assert.match(output,/120\.50,метро,'=1\+2/)
assert.ok(output.includes('"обед, чай"'))
assert.equal((await request(report)).total,1120.5)
const rejected = await request(tx+'/bulk',200,[{...item,category:' '+category},{...item,amount:1.000000001}])
assert.deepEqual(rejected.errors.map(e=>e.index),[0,1])
const rejectedCSV = await request(tx+'/import.csv',200,`amount,category,description,date\n1,${category} ,x,2026-03-01\n1.000000001,other,x,2026-03-01`)
assert.equal(rejectedCSV.rejected,2)
assert.equal((await request(report)).total,1120.5)
console.log('PASS auth, isolation, budgets, dates, reports, bulk, CSV')

if(process.argv.includes('--large-history')){
  token = (await request(register,201,account())).access_token
  for(let i=0;i<12;i++){
    const batch = Array.from({length:200},(_,j)=>({
      ...item, category:'group'+(j%8), description:'x'.repeat(2000)
    }))
    assert.equal((await request(tx+'/bulk?workers=8',200,batch)).accepted,200)
  }
  const history=await request(tx)
  assert.equal(history.length,2400)
  assert.equal(new Set(history.map(row=>row.id)).size,2400)
  const exported=await request(tx+'/export.csv')
  assert.ok(Buffer.byteLength(exported)>4*1024*1024)
  assert.equal(exported.trim().split('\n').length,2401)
  console.log('PASS 2400 transactions and CSV over 4 MiB')
}
