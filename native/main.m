// macOS foreground application. The local paper service lives exactly as long
// as the input pipe inherited from this window. No external browser is required.
#if __has_include(<Cocoa/Cocoa.h>)
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <Security/Security.h>
#else
#import "Interfaces.h"
#endif
#include <unistd.h>
#include "VaultPolicy.h"
#include <fcntl.h>
#include <errno.h>
#include <dispatch/dispatch.h>
#include <string.h>
#include <signal.h>

static NSApplication *app;
static void wipeBuffer(void *p, size_t n) {
    volatile unsigned char *bytes=(volatile unsigned char *)p;
    while(n--)*bytes++=0;
}
// Native helper IPC only. The web view can neither read this item nor supply
// keychain names. No synchronizable attributes are requested, so this is a
// local generic-password item in the user's default macOS keychain.
static NSData *localVaultKey(BOOL mayCreate, OSStatus *outcome) {
    NSDictionary *query=@{
        (__bridge id)kSecClass:(__bridge id)kSecClassGenericPassword,
        (__bridge id)kSecAttrService:@"local.akasha.paperreader",
        (__bridge id)kSecAttrAccount:@"plan-key-v1",
        (__bridge id)kSecMatchLimit:(__bridge id)kSecMatchLimitOne,
        (__bridge id)kSecReturnData:@YES
    };
    CFTypeRef result=NULL;
    OSStatus status=SecItemCopyMatching((__bridge CFDictionaryRef)query,&result);
    *outcome=status;
    id stored=(__bridge_transfer id)result;
    if(status==0){
        if(![stored isKindOfClass:[NSData class]]||[(NSData *)stored length]!=32)return nil;
        return stored;
    }
    // A denied or locked keychain must never cause the item to be replaced.
    if(!vaultMayAdd(mayCreate,status))return nil;
    *outcome=-1; // random source failure is not a missing item
    unsigned char bytes[32]={0};
    int randomStatus=SecRandomCopyBytes(kSecRandomDefault,sizeof bytes,bytes);
    NSData *key=randomStatus==0?[NSData dataWithBytes:bytes length:sizeof bytes]:nil;
    wipeBuffer(bytes,sizeof bytes);
    if(!key)return nil;
    NSDictionary *attributes=@{
        (__bridge id)kSecClass:(__bridge id)kSecClassGenericPassword,
        (__bridge id)kSecAttrService:@"local.akasha.paperreader",
        (__bridge id)kSecAttrAccount:@"plan-key-v1",
        (__bridge id)kSecValueData:key
    };
    *outcome=SecItemAdd((__bridge CFDictionaryRef)attributes,NULL);
    if(*outcome!=0)return nil;
    return key;
}
static void alert(NSString *title,NSString *body) {
    NSAlert *a = [NSAlert new];
    [a setMessageText:title]; [a setInformativeText:body ?: @""];
    [a runModal];
}
// The bridge belongs only to the reader's top-level document. Assets on
// the same server may be fetched as subresources but cannot replace it.
static BOOL readerDocument(NSString *origin, NSURL *url) {
    if(!origin || !url)return NO;
    NSString *s=[url absoluteString];
    return [s isEqualToString:origin] || [s hasPrefix:[origin stringByAppendingString:@"#"]];
}
static BOOL exportName(NSString *name) {
    if (![name length] || [name hasPrefix:@"."] || ![name isEqualToString:[name lastPathComponent]])return NO;
    NSArray *extensions=@[@"md",@"tex",@"txt",@"pdf",@"html",@"json",@"svg",@"zip",@"csv",@"tsv"];
    if (![extensions containsObject:[[name pathExtension] lowercaseString]])return NO;
    for(NSUInteger i=0;i<[name length];i++){
        unsigned short c=[name characterAtIndex:i];
        if(c<32 || (c>=127 && c<=159) || c==':' || c=='\\' ||
           (c>=0x202a && c<=0x202e) || (c>=0x2066 && c<=0x2069))return NO;
    }
    return YES;
}
// Only launch the application. No prompt, paper, URL or environment was
// provided by the renderer. A successful launch says nothing about login.
static void openChatGPT(void) {
    NSWorkspace *ws=[NSWorkspace sharedWorkspace];
    NSArray *identifiers=@[@"com.openai.codex", @"com.openai.chat"];
    NSString *homeApps=[[@"~/Applications" stringByExpandingTildeInPath] stringByAppendingString:@"/"];
    for(NSUInteger i=0;i<[identifiers count];i++){
        NSString *identifier=identifiers[i];
        NSArray *urls=[ws URLsForApplicationsWithBundleIdentifier:identifier];
        for(NSUInteger j=0;j<[urls count];j++){
            NSURL *url=[urls[j] URLByResolvingSymlinksInPath];
            NSString *path=[url path];
            if(![path hasPrefix:@"/Applications/"] && ![path hasPrefix:homeApps])continue;
            NSString *name=[path lastPathComponent];
            if(![name isEqualToString:@"ChatGPT.app"] && ![name isEqualToString:@"ChatGPT Classic.app"])continue;
            if(![[[NSBundle bundleWithURL:url] bundleIdentifier] isEqualToString:identifier])continue;
            [ws openApplicationAtURL:url configuration:[NSWorkspaceOpenConfiguration configuration]
                completionHandler:^(NSRunningApplication *running,NSError *err){
                    if(err||!running)dispatch_async(dispatch_get_main_queue(),^{
                        alert(@"无法打开 ChatGPT",[err localizedDescription]?:@"请手动打开 ChatGPT，再粘贴阅读指令。");
                    });
                }];
            return;
        }
    }
    alert(@"没有在“应用程序”中找到 ChatGPT",
          @"可以手动打开已安装的 ChatGPT，粘贴阅读指令并发送。若应用已改名或存放在其他位置，请从访达打开。");
}
static NSMenu *submenu(NSMenu *main, NSString *title) {
    NSMenu *m = [[NSMenu alloc] initWithTitle:title];
    NSMenuItem *item=[main addItemWithTitle:title action:NULL keyEquivalent:@""];
    [item setSubmenu:m];
    return m;
}
static void menus(void) {
    NSMenu *main = [[NSMenu alloc] initWithTitle:@""];
    NSMenu *program = submenu(main,@"虚空终端");
    [program addItemWithTitle:@"隐藏虚空终端" action:@selector(hide:) keyEquivalent:@"h"];
    [program addItem:[NSMenuItem separatorItem]];
    [program addItemWithTitle:@"退出虚空终端" action:@selector(terminate:) keyEquivalent:@"q"];
    NSMenu *edit = submenu(main,@"编辑");
    [edit addItemWithTitle:@"撤销" action:@selector(undo:) keyEquivalent:@"z"];
    [edit addItemWithTitle:@"重做" action:@selector(redo:) keyEquivalent:@"Z"];
    [edit addItem:[NSMenuItem separatorItem]];
    [edit addItemWithTitle:@"剪切" action:@selector(cut:) keyEquivalent:@"x"];
    [edit addItemWithTitle:@"复制" action:@selector(copy:) keyEquivalent:@"c"];
    [edit addItemWithTitle:@"粘贴" action:@selector(paste:) keyEquivalent:@"v"];
    [edit addItemWithTitle:@"全选" action:@selector(selectAll:) keyEquivalent:@"a"];
    NSMenu *win = submenu(main,@"窗口");
    [win addItemWithTitle:@"最小化" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
    [win addItemWithTitle:@"缩放" action:@selector(performZoom:) keyEquivalent:@""];
    [win addItemWithTitle:@"关闭" action:@selector(performClose:) keyEquivalent:@"w"];
    [app setMainMenu:main];
}

@interface Reader:NSObject <NSApplicationDelegate,NSWindowDelegate,WKUIDelegate,WKNavigationDelegate,WKScriptMessageHandler> {
    NSWindow *window;
    WKWebView *view;
    NSTask *service;
    NSPipe *commands,*output;
    NSString *origin;
    int rounds;
    char line[256];
    size_t used;
    BOOL quitting,flushPending;
    NSUInteger flushID;
    dispatch_queue_t vaultQueue;
    dispatch_source_t vaultEvents;
}
@end
@implementation Reader
- (void)failed:(NSString*)why {
    if(quitting)return;
    quitting=YES;
    alert(@"虚空终端遇到问题",why);
    [app terminate:nil];
}
- (void)applicationDidFinishLaunching:(NSNotification*)n {
    menus();
    window=[[NSWindow alloc] initWithContentRect:NSMakeRect(0,0,1280,800)
            styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskMiniaturizable|NSWindowStyleMaskResizable
            backing:NSBackingStoreBuffered defer:NO];
    [window setReleasedWhenClosed:NO]; [window setMinSize:NSMakeSize(920,610)];
    [window setDelegate:self];
    [window setTitle:@"虚空终端 · 正在打开论文库"];
    [window center]; [window setFrameAutosaveName:@"AkashaReaderWindow"];
    WKWebViewConfiguration *config=[WKWebViewConfiguration new];
    [config setWebsiteDataStore:[WKWebsiteDataStore nonPersistentDataStore]];
    [[config userContentController] addScriptMessageHandler:self name:@"akasha"];
    view=[[WKWebView alloc] initWithFrame:[[window contentView] bounds] configuration:config];
    [view setAutoresizingMask:NSViewWidthSizable|NSViewHeightSizable];
    [view setUIDelegate:self]; [view setNavigationDelegate:self];
    [window setContentView:view]; [window makeKeyAndOrderFront:nil]; [window makeFirstResponder:view];
    [app activateIgnoringOtherApps:YES];
    NSString *path=[[[NSBundle mainBundle] bundlePath] stringByAppendingPathComponent:@"Contents/Helpers/AkashaService"];
    service=[NSTask new]; [service setExecutableURL:[NSURL fileURLWithPath:path]];
    [service setArguments:@[@"--native"]];
    output=[NSPipe pipe]; commands=[NSPipe pipe];
    [service setStandardOutput:output]; [service setStandardInput:commands];
    NSError *err=nil;
    if(![service launchAndReturnError:&err]){[self failed:[err localizedDescription]];return;}
    int fd=[[output fileHandleForReading] fileDescriptor];
    if(fcntl(fd,F_SETFL,fcntl(fd,F_GETFL,0)|O_NONBLOCK)<0){[self failed:@"无法读取本机服务状态。"];return;}
    [NSTimer scheduledTimerWithTimeInterval:0.08 target:self selector:@selector(waitForService:) userInfo:nil repeats:YES];
}
- (void)waitForService:(NSTimer*)t {
    int fd=[[output fileHandleForReading] fileDescriptor];
    // Consume only the address line. A following IPC request can already be
    // buffered in the same pipe at the moment the service becomes ready.
    while(used<sizeof line){
        ssize_t got=read(fd,line+used,1);
        if(got<0&&(errno==EAGAIN||errno==EINTR)&&++rounds<750)return;
        if(got!=1||line[used++]=='\n')break;
    }
    [t invalidate];
    if(!used||line[used-1]!='\n'){[self failed:@"论文库服务未启动。请检查磁盘空间和用户目录权限。"];return;}
    NSString *s=[[NSString alloc] initWithBytes:line length:used-1 encoding:NSUTF8StringEncoding];
    if([s isEqualToString:@"LOCKED"]){
        [self failed:@"旧版仍在运行。请在旧版设置的“本机存储与退出”中点“退出程序”，然后重开新版。如果旧版页面已经关闭，双击旧版图标重新打开，或在活动监视器中退出旧版 Akasha。"];return;
    }
    line[used-1]=0;
    size_t portStart=strlen("http://127.0.0.1:");
    if(![s hasPrefix:@"http://127.0.0.1:"]){[self failed:@"本机服务地址无效。"];return;}
    size_t portLength=strspn(line+portStart,"0123456789");
    size_t end=portStart+portLength+1;
    if(!portLength || portLength>5 || used!=end+66 || line[end-1]!='/' || line[end]!='#' ||
       strspn(line+end+1,"0123456789abcdef")!=64){
        [self failed:@"本机服务启动信息不完整。请退出并重新打开虚空终端。"];return;
    }
    origin=[[NSString alloc] initWithBytes:line length:end encoding:NSUTF8StringEncoding];
    wipeBuffer(line,sizeof line);used=0;
    // A helper can exit between the isRunning check and the write. The pipe
    // must yield EPIPE instead of terminating the UI in that case.
    if(fcntl([[commands fileHandleForWriting] fileDescriptor],F_SETNOSIGPIPE,1)<0)
        signal(SIGPIPE,SIG_IGN);
    vaultQueue=dispatch_queue_create("local.akasha.paperreader.vault",DISPATCH_QUEUE_SERIAL);
    // Only a complete command from the helper can request an item. No timer,
    // launch-time probe, or Keychain availability check.
    vaultEvents=dispatch_source_create(DISPATCH_SOURCE_TYPE_READ,fd,0,dispatch_get_main_queue());
    if(!vaultEvents){[self failed:@"无法建立本机服务通信。"];return;}
    dispatch_source_set_event_handler(vaultEvents,^{ [self readVaultRequest]; });
    dispatch_resume(vaultEvents);
    [window setTitle:@"虚空终端"];
    [view loadRequest:[NSURLRequest requestWithURL:[NSURL URLWithString:s]]];
    [NSTimer scheduledTimerWithTimeInterval:2.0 target:self selector:@selector(checkService:) userInfo:nil repeats:YES];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,30*NSEC_PER_SEC),dispatch_get_main_queue(),^{
        if(self->quitting || self->flushPending)return;
        NSString *script=@"document.querySelector('#rail button') ? 'ok' : (document.getElementById('stage')?.innerText || '').trim()";
        [self->view evaluateJavaScript:script completionHandler:^(id state,NSError *error){
            if(self->quitting||self->flushPending)return;
            if(error||![state isKindOfClass:[NSString class]]||[state isEqual:@""]||[state isEqual:@"正在打开本机论文库…"])
                [self failed:@"内置阅读界面未能加载。请确认应用完整并更新系统的 Safari 组件后重试。"];
        }];
    });
}
- (void)readVaultRequest {
    if(quitting||![service isRunning]){dispatch_source_cancel(vaultEvents);return;}
    int fd=[[output fileHandleForReading] fileDescriptor];
    while(used<sizeof line){
        ssize_t result=read(fd,line+used,1);
        if(result<0&&(errno==EAGAIN||errno==EINTR))return;
        if(result!=1){dispatch_source_cancel(vaultEvents);return;}
        if(line[used++]=='\n')break;
    }
    const char *create="AKASHA-KEY-CREATE\n",*lookup="AKASHA-KEY-READ\n";
    BOOL mayCreate=used==strlen(create)&&!memcmp(line,create,used);
    BOOL known=mayCreate||(used==strlen(lookup)&&!memcmp(line,lookup,used));
    wipeBuffer(line,sizeof line);used=0;
    dispatch_async(vaultQueue,^{
        @autoreleasepool{
            OSStatus status=-1;
            NSData *key=known?localVaultKey(mayCreate,&status):nil;
            // Fixed status vocabulary only. Never forward a system description.
            const char *failure=vaultFailureLine(status);
            NSData *encoded=[key base64EncodedDataWithOptions:0];
            dispatch_async(dispatch_get_main_queue(),^{
                if(self->quitting||![self->service isRunning])return;
                int outputFD=[[self->commands fileHandleForWriting] fileDescriptor];
                char reply[49]={0};
                size_t count=strlen(failure);
                memcpy(reply,failure,count);
                if([encoded length]==44){
                    memcpy(reply,"KEY ",4);memcpy(reply+4,[encoded bytes],44);reply[48]='\n';count=49;
                }
                ssize_t n;
                do{n=write(outputFD,reply,count);}while(n<0&&errno==EINTR);
                wipeBuffer(reply,sizeof reply);
                if(n!=(ssize_t)count&&[self->service isRunning])
                    [self failed:@"本机授权存储服务通信中断。请重新启动应用。"];
            });
        }
    });
}
- (void)checkService:(NSTimer*)t{
    if(!quitting&&!flushPending&&![service isRunning]){
        [t invalidate];[self failed:@"本机论文库服务已退出。请重新打开应用，已保存的内容会保留。"];
    }
}
- (BOOL)windowShouldClose:(NSWindow*)sender{
    if(quitting)return YES;
    [app terminate:nil];
    return NO;
}
- (void)finishFlush:(NSUInteger)generation success:(BOOL)success {
    if(!flushPending||generation!=flushID)return;
    ++flushID; // Invalidate a late timeout or callback while the alert is modal.
    if(!success){
        NSAlert *a=[NSAlert new];
        [a setMessageText:@"尚未确认笔记保存完成"];
        [a setInformativeText:@"请返回检查笔记或复制未保存的文字。现在退出可能丢失最近的更改。"];
        [a addButtonWithTitle:@"返回检查"];[a addButtonWithTitle:@"仍然退出"];
        success=[a runModal]==NSAlertSecondButtonReturn;
    }
    flushPending=NO;
    quitting=success;
    [app replyToApplicationShouldTerminate:success];
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication*)sender{
    if(quitting||!origin||![view URL]||![service isRunning])return NSTerminateNow;
    if(flushPending)return NSTerminateLater;
    flushPending=YES;
    const NSUInteger generation=++flushID;
    [view callAsyncJavaScript:@"if (typeof window.akashaBeforeClose === 'function' && (await window.akashaBeforeClose()) === false) return 'stop'; return 'ok';"
                arguments:nil inFrame:nil inContentWorld:[WKContentWorld pageWorld]
                completionHandler:^(id result,NSError *err){
                    [self finishFlush:generation success:(!err&&[result isEqual:@"ok"])];
                }];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,10*NSEC_PER_SEC),dispatch_get_main_queue(),^{
        [self finishFlush:generation success:NO];
    });
    return NSTerminateLater;
}
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication*)a{return YES;}
- (void)applicationWillTerminate:(NSNotification*)n{
    quitting=YES;
    if(vaultEvents)dispatch_source_cancel(vaultEvents);
    [[commands fileHandleForWriting] closeFile];
}
- (void)webView:(WKWebView*)webView decidePolicyForNavigationAction:(WKNavigationAction*)action decisionHandler:(void(^)(WKNavigationActionPolicy))reply{
    NSURL *u=[[action request] URL]; NSString *s=[u absoluteString];
    if(webView==view&&readerDocument(origin,u)&&[[action targetFrame] isMainFrame]){reply(WKNavigationActionPolicyAllow);return;}
    reply(WKNavigationActionPolicyCancel);
    if(webView==view&&readerDocument(origin,[view URL])&&[action navigationType]==WKNavigationTypeLinkActivated&&
       ([s isEqualToString:@"https://chatgpt.com/download/"]||[s isEqualToString:@"https://chatgpt.com/settings/usage"]))
        [[NSWorkspace sharedWorkspace] openURL:u];
}
- (void)webView:(WKWebView*)w runOpenPanelWithParameters:(WKOpenPanelParameters*)p initiatedByFrame:(WKFrameInfo*)f completionHandler:(void(^)(NSArray *))done{
    if(w!=view||!readerDocument(origin,[w URL])||![f isMainFrame]||![service isRunning]){done(nil);return;}
    NSOpenPanel *panel=[NSOpenPanel openPanel];
    [panel setCanChooseFiles:YES];[panel setCanChooseDirectories:NO];
    [panel setAllowsMultipleSelection:[p allowsMultipleSelection]];
    done([panel runModal]==NSModalResponseOK?[panel URLs]:nil);
}
- (void)userContentController:(WKUserContentController*)c didReceiveScriptMessage:(WKScriptMessage*)m {
    if([m webView]!=view||!readerDocument(origin,[view URL])||
       ![[m frameInfo] isMainFrame]||![[m body] isKindOfClass:[NSDictionary class]])return;
    NSDictionary *d=[m body];
    if([d[@"command"] isEqual:@"quit"]){quitting=YES;[app terminate:nil];return;}
    if(![service isRunning])return;
    if([d[@"command"] isEqual:@"chatgpt"]){openChatGPT();return;}
    if(![d[@"command"] isEqual:@"save"]||![d[@"name"] isKindOfClass:[NSString class]]||![d[@"data"] isKindOfClass:[NSString class]])return;
    NSString *name=d[@"name"];
    if(!exportName(name)){alert(@"无法保存",@"文件名含不可见字符、路径或不支持的扩展名。请检查题名。");return;}
    NSSavePanel *panel=[NSSavePanel savePanel];
    [panel setNameFieldStringValue:name];
    if([panel runModal]!=NSModalResponseOK)return;
    NSURL *destination=[panel URL];
    NSString *destName=[[destination path] lastPathComponent];
    if(![destination isFileURL]||!exportName(destName)||
       ![[[destName pathExtension] lowercaseString] isEqualToString:[[name pathExtension] lowercaseString]]){
        alert(@"文件未保存",@"请使用普通文件名并保留原扩展名。");return;
    }
    NSData *file=[[NSData alloc] initWithBase64EncodedString:d[@"data"] options:0];
    NSError *err=nil;
    if(!file||![file writeToURL:destination options:NSDataWritingAtomic error:&err])
        alert(@"保存失败",[err localizedDescription]?:@"文件内容不完整。");
}
- (void)webView:(WKWebView*)w didFailProvisionalNavigation:(WKNavigation*)nav withError:(NSError*)e{ if([e code]==-999 || ([e code]==102 && [[e domain] isEqualToString:@"WebKitErrorDomain"]))return; [self failed:@"本机阅读页无法载入。请退出并重新打开应用。"]; }
- (void)webView:(WKWebView*)w didFailNavigation:(WKNavigation*)nav withError:(NSError*)e{
    [self webView:w didFailProvisionalNavigation:nav withError:e];
}
- (void)webViewWebContentProcessDidTerminate:(WKWebView*)w{
    [self failed:@"界面进程已停止。请重新打开虚空终端，已保存的论文会保留。"];
}
@end
static Reader *reader;
int main(int argc,char **argv) {
    @autoreleasepool {
        app=[NSApplication sharedApplication];
        [app setActivationPolicy:NSApplicationActivationPolicyRegular];
        reader=[Reader new];[app setDelegate:reader];[app run];
    }
    return 0;
}
