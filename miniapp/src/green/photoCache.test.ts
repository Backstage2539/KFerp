import {afterEach,beforeEach,describe,expect,it,vi} from 'vitest'
import {accessSync,copyFileSync,existsSync,mkdirSync,mkdtempSync,readFileSync,readdirSync,renameSync,rmSync,statSync,unlinkSync,writeFileSync} from 'node:fs'
import {tmpdir} from 'node:os'
import {join} from 'node:path'
import {choosePhoto, downloadPhoto} from './api'
import {clearGreenPhotoFiles} from '../utils/greenPhotoFiles'

const session=vi.hoisted(()=>({token:'token',employeeID:7,accountType:'employee',permissions:['green_batches.write']}))
vi.mock('../stores/session',()=>({useSessionStore:()=>session}))
const first='11111111-1111-4111-8111-111111111111'
const second='22222222-2222-4222-8222-222222222222'
let root:string
let failDownload=false
const fs={accessSync,mkdirSync:(p:string)=>mkdirSync(p,{recursive:true}),readdirSync,renameSync,unlinkSync,copyFileSync,rmdirSync:(p:string)=>rmSync(p,{recursive:true,force:true}),
 statSync:(p:string)=>({size:statSync(p).size,lastModifiedTime:statSync(p).mtimeMs}),
 readFileSync:(p:string)=>readFileSync(p).subarray(0,3).toString('hex')}
const downloads=vi.fn(({success}:any)=>queueMicrotask(()=>success({statusCode:failDownload?403:200,tempFilePath:join(root,'temp.jpg')})))
beforeEach(()=>{
 vi.stubEnv('VITE_KFERP_ENVIRONMENT','development')
 vi.stubEnv('VITE_KFERP_API_BASE','https://dev.qacoohee.com/app')
 root=mkdtempSync(join(tmpdir(),'green-photo-'))
 writeFileSync(join(root,'temp.jpg'),Buffer.from([255,216,255,217]))
 session.employeeID=7;session.token='token';session.permissions=['green_batches.write']
 failDownload=false;downloads.mockClear()
 vi.stubGlobal('wx',{env:{USER_DATA_PATH:root},getFileSystemManager:()=>fs})
 vi.stubGlobal('uni',{downloadFile:downloads})
})
afterEach(()=>{vi.unstubAllGlobals();vi.unstubAllEnvs();rmSync(root,{recursive:true,force:true})})
describe('生豆照片缓存',()=>{
 it('concurrent thumbnails and reopening use one download until the photo ID changes',async()=>{
  const paths=await Promise.all([downloadPhoto(first,'token'),downloadPhoto(first,'token')])
  expect(downloads).toHaveBeenCalledTimes(1)
  expect(paths[0]).not.toBe(join(root,'temp.jpg'))
  expect(existsSync(paths[0])).toBe(true)
  expect(paths[0]).toBe(paths[1])
  vi.resetModules()
  const fresh=await import('./api')
  expect(await fresh.downloadPhoto(first,'token')).toBe(paths[0])
  expect(downloads).toHaveBeenCalledTimes(1)
  expect(await fresh.downloadPhoto(second,'token')).not.toBe(paths[0])
  expect(downloads).toHaveBeenCalledTimes(2)
  expect(downloads.mock.calls[0][0].url).toContain('?view=compact')
 })
 it('redownloads a missing file and isolates cached photographs by employee',async()=>{
  const a=await downloadPhoto(first,'token')
  unlinkSync(a)
  await downloadPhoto(first,'token')
  expect(downloads).toHaveBeenCalledTimes(2)
  session.employeeID=9
  expect(await downloadPhoto(first,'token')).not.toBe(a)
  expect(downloads).toHaveBeenCalledTimes(3)
  session.permissions=[]
  failDownload=true
  await expect(downloadPhoto(first,'token')).rejects.toThrow()
 })
 it('uses the compressed upload for the first preview without a download',async()=>{
  const source=join(root,'camera.jpg'), compact=join(root,'result.jpg')
  writeFileSync(source,Buffer.alloc(700000))
  writeFileSync(compact,Buffer.concat([Buffer.from([255,216,255]),Buffer.alloc(260000)]))
  const uploadFile=vi.fn((o:any)=>o.success({statusCode:201,data:JSON.stringify({id:first})}))
  Object.assign(uni,{
   chooseImage:async()=>({tempFilePaths:[source]}),getImageInfo:async()=>({width:3000,height:2000}),
   compressImage:(o:any)=>o.success({tempFilePath:compact}), uploadFile,
  })
  expect((await choosePhoto()).id).toBe(first)
  expect(uploadFile.mock.calls[0][0].filePath).toBe(compact)
  expect(readFileSync(await downloadPhoto(first,'token')).equals(readFileSync(compact))).toBe(true)
  expect(downloads).not.toHaveBeenCalled()
 })
 it('can still display a downloaded photo when persistent storage is full',async()=>{
  const copy=vi.spyOn(fs,'copyFileSync').mockImplementationOnce(()=>{throw new Error('quota')})
  try {
   expect(await downloadPhoto(first,'token')).toBe(join(root,'temp.jpg'))
   expect(await downloadPhoto(first,'token')).not.toBe(join(root,'temp.jpg'))
   expect(downloads).toHaveBeenCalledTimes(2)
  } finally {copy.mockRestore()}
 })
 it('invalidates outstanding downloads when access is cleared',async()=>{
  const pending=downloadPhoto(first,'token')
  clearGreenPhotoFiles()
  await expect(pending).rejects.toThrow()
 })
 it('does not cache an HTTP failure or complete a download after logout',async()=>{
  failDownload=true
  await expect(downloadPhoto(first,'token')).rejects.toThrow()
  failDownload=false
  const pending=downloadPhoto(first,'token')
  session.token=''
  await expect(pending).rejects.toThrow()
  session.token='token'
  await downloadPhoto(first,'token')
  expect(downloads).toHaveBeenCalledTimes(3)
 })
})
