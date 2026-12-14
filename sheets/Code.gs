/** @OnlyCurrentDoc */
function onOpen() {
  SpreadsheetApp.getUi().createMenu('TaskGo')
    .addItem('Оформить таблицу', 'styleWorkbook')
    .addSeparator()
    .addItem('Подключить демоаккаунт', 'connectDemo')
    .addItem('Войти или зарегистрироваться', 'showLogin')
    .addItem('Отправить новые строки и обновить отчёт', 'syncAll')
    .addItem('Обновить отчёт', 'refreshReport')
    .addItem('Включить отправку по флажку', 'enableSending')
    .addItem('Выйти', 'logout').addToUi();
}

function styleWorkbook() {
  const book=SpreadsheetApp.getActive();
  const pages=[
    ['Бюджеты','Месячные бюджеты','Лимит действует для каждой категории в пределах месяца.',[190,155,250,115],5],
    ['Расходы','Журнал расходов','Вводите покупки в жёлтые ячейки. Для отправки используйте меню TaskGo.',[145,145,190,130,260,115],5],
    ['Отчёт','Расходы за период','Выберите даты и нажмите «TaskGo → Обновить отчёт».',[215,165,155,180],9]
  ];
  if (pages.some(([name])=>!book.getSheetByName(name))) {
    throw Error('Нужны листы «Бюджеты», «Расходы» и «Отчёт» из шаблона TaskGo.');
  }
  const money='#,##0.00" ₽"';
  for (const [name,title,hint,widths,header] of pages) {
    const sheet=book.getSheetByName(name);
    const report=name==='Отчёт', expenses=name==='Расходы';
    const count=widths.length;
    const n=sheet.getMaxRows()-header;
    sheet.setHiddenGridlines(true);
    sheet.setFrozenRows(header);
    sheet.setTabColor(report?'#00796B':expenses?'#2463A6':'#AC691F');
    sheet.setColumnWidth(1,22);
    widths.forEach((width,i)=>sheet.setColumnWidth(i+2,width));
    sheet.setRowHeight(2,44);
    sheet.setRowHeight(3,30);
    sheet.setRowHeight(header,34);
    sheet.setRowHeights(header+1,n,29);
    sheet.getRange(2,2,sheet.getMaxRows()-1,count).setFontFamily('Arial')
      .setFontSize(11).setFontColor('#18364A').setVerticalAlignment('middle');
    sheet.getRange(2,2,1,count).setBackground('#13354B').setFontColor('#FFFFFF')
      .setFontWeight('bold').setFontSize(16);
    sheet.getRange('B2').setValue(title);
    sheet.getRange(3,2,1,count).setBackground('#E6F3F0').setFontColor('#165F59').setFontSize(10);
    sheet.getRange('B3').setValue(hint);
    sheet.getRange(header,2,1,count).setBackground('#116B64').setFontColor('#FFFFFF')
      .setFontWeight('bold').setHorizontalAlignment('center');
    if (report) {
      sheet.setRowHeight(5,32);
      sheet.setRowHeight(6,42);
      sheet.setRowHeight(7,28);
      for (const address of ['C5','E5']) {
        sheet.getRange(address).setNumberFormat('yyyy-mm-dd').setBackground('#FFF0CB')
          .setHorizontalAlignment('center').setFontColor('#174E89');
      }
      sheet.getRange('B5').setValue('С');
      sheet.getRange('D5').setValue('По').setHorizontalAlignment('center');
      sheet.getRange('B6:E6').setBackground('#E6F3F0').setFontSize(14).setFontWeight('bold');
      sheet.getRange('C6').setNumberFormat(money).setFontColor('#006356');
      sheet.getRange('B7:E7').setFontSize(10).setFontColor('#486575');
      sheet.getRange(10,3,n,2).setNumberFormat(money);
      sheet.getRange(10,5,n,1).setNumberFormat('0.0%').setFontWeight('bold').setFontColor('#006356');
    } else {
      sheet.getRange(6,2,n,expenses?4:2).setBackground('#FFF6DF').setFontColor('#174E89');
      if (expenses) sheet.getRange(6,2,n,1).setNumberFormat('yyyy-mm-dd').setHorizontalAlignment('center');
      sheet.getRange(6,expenses?5:3,n,1).setNumberFormat(money);
      sheet.getRange(6,expenses?6:4,n,1).setBackground('#F0F6F5').setWrap(true);
    }
  }
  book.rename('TaskGo — Аналитика личных расходов');
  book.setActiveSheet(book.getSheetByName('Отчёт'));
  book.toast('Оформление обновлено. Данные сохранены.', 'TaskGo');
}

function connectDemo() {
  const ui=SpreadsheetApp.getUi();
  const answer=ui.prompt('Демоаккаунт TaskGo', 'Введите HTTPS-адрес своего Gateway без /ping. Будет создан отдельный учебный аккаунт.', ui.ButtonSet.OK_CANCEL);
  if (answer.getSelectedButton()!==ui.Button.OK) return;
  const id=Utilities.getUuid();
  signIn({base:answer.getResponseText(), action:'register', email:id+'@example.org', password:Utilities.getUuid()});
  ui.alert('Демоаккаунт подключён. В меню TaskGo выберите «Отправить новые строки и обновить отчёт».');
}

function showLogin() {
  const page = HtmlService.createHtmlOutput(`
    <style>body{font:15px Arial;color:#15394a} input,button{padding:9px;margin:6px 0;width:100%;box-sizing:border-box}button{background:#13675c;color:white;border:0}</style>
    <form onsubmit="submitForm(this);return false">
      Адрес Gateway<input type="url" name="base" required placeholder="https://api.example.org">
      Почта<input type="email" name="email" required>
      Пароль<input type="password" name="password" required minlength="8">
      <select name="action"><option value="login">Вход</option><option value="register">Регистрация</option></select>
      <button>Продолжить</button><div id="msg"></div>
    </form>
    <script>
    function submitForm(form){
      form.querySelector('button').disabled=true;
      google.script.run.withSuccessHandler(()=>google.script.host.close())
        .withFailureHandler(e=>{document.getElementById('msg').textContent=e.message;form.querySelector('button').disabled=false})
        .signIn(form);
    }
    </script>`).setWidth(380).setHeight(355);
  SpreadsheetApp.getUi().showModalDialog(page, 'TaskGo');
}

function signIn(form) {
  const base = form.base.trim().replace(/\/$/, '');
  if (!/^https:\/\/[a-z0-9.-]+(:\d+)?$/i.test(base)) throw Error('Нужен HTTPS-адрес без пути');
  const action = form.action === 'register' ? 'register' : 'login';
  const session = call_(base, '/api/auth/'+action, '', {email:form.email, password:form.password});
  if (!session.access_token) throw Error('Нет токена');
  PropertiesService.getUserProperties().setProperties({base,token:session.access_token});
}

function logout() {
  const props = PropertiesService.getUserProperties();
  props.deleteProperty('token');
  props.deleteProperty('base');
  ScriptApp.getProjectTriggers().filter(t=>t.getHandlerFunction()==='sendChecked').forEach(t=>ScriptApp.deleteTrigger(t));
}

function call_(base, path, token, body) {
  const options = {method:body?'post':'get', muteHttpExceptions:true, followRedirects:false,
    headers:token?{Authorization:'Bearer '+token}:{}};
  if (body) {
    options.contentType='application/json';
    options.payload=JSON.stringify(body);
  }
  const res=UrlFetchApp.fetch(base+path,options);
  const code=res.getResponseCode();
  if (code===401) throw Error(token?'Войдите заново':'Проверьте почту и пароль');
  if (code>=500 || code>=300 && code<400) throw Error('HTTP '+code+' — проверьте результат перед повтором');
  const json=JSON.parse(res.getContentText());
  if (code>=400) throw Error(json.error || 'HTTP '+code);
  return json;
}

function api_(path, body) {
  const p=PropertiesService.getUserProperties().getProperties();
  if (!p.token) throw Error('Сначала войдите через меню TaskGo');
  return call_(p.base,path,p.token,body);
}

function sheetDate_(sheet, address) {
  const range=sheet.getRange(address);
  const raw=range.getValue();
  // Keep the calendar day shown by Sheets, even when the script uses a different time zone.
  const value=Object.prototype.toString.call(raw)==='[object Date]' ? range.getDisplayValue() : raw;
  return date_(value, sheet.getName()+'!'+address);
}

function date_(value, cell) {
  const invalid=()=>Error('Дата в '+cell+': укажите ГГГГ-ММ-ДД или ДД.ММ.ГГГГ');
  // Spreadsheet serial dates count days from 1899-12-30.
  if (typeof value==='number') {
    if (!Number.isFinite(value) || value<1 || value>=2958466) throw invalid();
    return new Date(Date.UTC(1899,11,30)+Math.floor(value)*86400000).toISOString().slice(0,10);
  }
  const text=String(value).trim();
  const iso=text.match(/^(\d{4}-\d{2}-\d{2})(?:T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z?)?$/);
  const ru=text.match(/^(\d{1,2})\.(\d{1,2})\.(\d{4})$/);
  if (!iso && !ru) throw invalid();
  const day=iso ? iso[1] : [ru[3],ru[2].padStart(2,'0'),ru[1].padStart(2,'0')].join('-');
  const parsed=new Date(day+'T00:00:00Z');
  if (!Number.isFinite(parsed.getTime()) || parsed.toISOString().slice(0,10)!==day) throw invalid();
  return day;
}

function locked_(run) {
  const lock=LockService.getDocumentLock();
  lock.waitLock(15000);
  try {run(); SpreadsheetApp.flush()} finally {lock.releaseLock()}
}

function sendRow_(sheet,row) {
  const expense=sheet.getName()==='Расходы';
  const status=sheet.getRange(row,expense?6:4);
  const data=sheet.getRange(row,2,1,expense?4:2).getValues()[0];
  const previous=String(status.getValue());
  // Only retry local date validation errors, which occur before the POST.
  const retryDate=expense && (previous==='Ошибка: Введите дату ГГГГ-ММ-ДД' ||
    previous.startsWith('Ошибка: Дата в ') ||
    previous.startsWith('Ошибка: Недопустимый аргумент: timeZone.'));
  if (previous && !retryDate) return;
  if (data.every(x=>x==='')) return;
  try {
    const category=String(data[expense?1:0]).trim();
    const amount=data[expense?3:1];
    if (!category || typeof amount!=='number' || amount<=0) throw Error('Проверьте категорию и сумму');
    const body=expense?{date:sheetDate_(sheet,'B'+row),category,description:String(data[2]),amount}:{category,limit:amount};
    status.setValue('Отправка…');
    SpreadsheetApp.flush();
    const saved=api_(expense?'/api/transactions':'/api/budgets',body);
    status.setValue(expense?'Записано №'+saved.id:'Сохранено');
  } catch(e) {
    status.setValue(e.message==='budget exceeded'?'Отклонено: превышен бюджет':'Ошибка: '+e.message);
    throw e;
  }
}

function syncAll() {
  locked_(()=>{
    for (const name of ['Бюджеты','Расходы']) {
      const sheet=SpreadsheetApp.getActive().getSheetByName(name);
      const last=sheet.getLastRow();
      for(let row=6;row<=last;row++) sendRow_(sheet,row);
    }
    report_();
  });
}

function refreshReport() {locked_(report_)}

function report_() {
  const sheet=SpreadsheetApp.getActive().getSheetByName('Отчёт');
  const from=sheetDate_(sheet,'C5'), to=sheetDate_(sheet,'E5');
  const report=api_('/api/reports/summary?from='+from+'&to='+to);
  const rows=report.by_category.map(x=>[/^[=+@-]/.test(x.category)?"'"+x.category:x.category,
    x.total,x.budget_limit??'—',x.budget_percent==null?'—':x.budget_percent/100]);
  const extra=rows.length+9-sheet.getMaxRows();
  if(extra>0) sheet.insertRowsAfter(sheet.getMaxRows(),extra);
  sheet.getRange(10,2,sheet.getMaxRows()-9,4).clearContent();
  if(rows.length){
    sheet.getRange(10,2,rows.length,4).setValues(rows);
    sheet.getRange(10,5,rows.length,1).setNumberFormat('0.0%');
  }
  sheet.getRange('C6').setValue(report.total);
  sheet.getRange('B7').setValue('Данные API за '+from+' — '+to);
}

function enableSending() {
  const book=SpreadsheetApp.getActive();
  for(const [name,col] of [['Расходы',7],['Бюджеты',5]]) {
    book.getSheetByName(name).getRange(6,col,100,1).insertCheckboxes();
  }
  if(!ScriptApp.getProjectTriggers().some(t=>t.getHandlerFunction()==='sendChecked'))
    ScriptApp.newTrigger('sendChecked').forSpreadsheet(book).onEdit().create();
}

function sendChecked(e) {
  const cell=e.range, sheet=cell.getSheet();
  const col={'Расходы':7,'Бюджеты':5}[sheet.getName()];
  if(cell.getColumn()!==col || cell.getRow()<6 || e.value!=='TRUE') return;
  locked_(()=>{
    try {sendRow_(sheet,cell.getRow());report_()} finally {cell.setValue(false)}
  });
}
