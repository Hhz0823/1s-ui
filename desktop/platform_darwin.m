#import <Cocoa/Cocoa.h>
#import <Security/Security.h>
#import <SystemConfiguration/SystemConfiguration.h>
#import <string.h>

static NSMutableDictionary *item(char *account) {
 return [@{ (id)kSecClass:(id)kSecClassGenericPassword, (id)kSecAttrService:@"com.onesui.desktop.monitor",
             (id)kSecAttrAccount:[NSString stringWithUTF8String:account] } mutableCopy];
}
int saveCredential(char *account,char *value){
 @autoreleasepool {
  NSMutableDictionary *q=item(account);
  NSData *data=[NSData dataWithBytes:value length:strlen(value)];
  OSStatus s=SecItemUpdate((CFDictionaryRef)q,(CFDictionaryRef)@{(id)kSecValueData:data});
  if(s==errSecItemNotFound){
   q[(id)kSecValueData]=data;
   q[(id)kSecAttrAccessible]=(id)kSecAttrAccessibleWhenUnlockedThisDeviceOnly;
   s=SecItemAdd((CFDictionaryRef)q,NULL);
  }
  [q release];return (int)s;
 }
}
char *getCredential(char *account){
 @autoreleasepool {
  NSMutableDictionary *q=item(account);
  q[(id)kSecReturnData]=@YES;
  CFTypeRef raw=NULL;
  OSStatus s=SecItemCopyMatching((CFDictionaryRef)q,&raw);
  [q release];
  if(s!=errSecSuccess||!raw)return NULL;
  NSString *value=[[NSString alloc] initWithData:(NSData*)raw encoding:NSUTF8StringEncoding];
  CFRelease(raw);
  char *result=value?strdup([value UTF8String]):NULL;
  [value release];return result;
 }
}
int removeCredential(char *account){
 @autoreleasepool {
  NSMutableDictionary *q=item(account);
  OSStatus s=SecItemDelete((CFDictionaryRef)q);
  [q release];
  return s==errSecItemNotFound?0:(int)s;
 }
}

// Keep PAC URL, bypass domains and unrelated network options untouched.
static NSArray *fields(void){
 return @[@"HTTPEnable",@"HTTPProxy",@"HTTPPort",@"HTTPSEnable",@"HTTPSProxy",@"HTTPSPort",
          @"SOCKSEnable",@"SOCKSProxy",@"SOCKSPort",@"ProxyAutoConfigEnable",@"ProxyAutoDiscoveryEnable"];
}
static NSDictionary *subset(SCNetworkProtocolRef protocol){
 NSDictionary *config=(NSDictionary*)SCNetworkProtocolGetConfiguration(protocol);
 NSMutableDictionary *out=[NSMutableDictionary dictionary];
 for(NSString *key in fields())if(config[key])out[key]=config[key];
 return out;
}
static SCNetworkProtocolRef proxies(SCPreferencesRef prefs,NSString *sid){
 SCNetworkServiceRef service=SCNetworkServiceCopy(prefs,(CFStringRef)sid);
 if(!service)return NULL;
 SCNetworkProtocolRef proto=SCNetworkServiceCopyProtocol(service,kSCNetworkProtocolTypeProxies);
 CFRelease(service);
 return proto;
}
char *copySettings(char *serviceID){
 @autoreleasepool {
  NSString *sid=[NSString stringWithUTF8String:serviceID];
  if(!sid.length){
   SCDynamicStoreRef store=SCDynamicStoreCreate(NULL,CFSTR("1S-UI Desktop"),NULL,NULL);
   if(!store)return NULL;
   for(NSString *k in @[@"State:/Network/Global/IPv4",@"State:/Network/Global/IPv6"]){
    NSDictionary *values=[(NSDictionary*)SCDynamicStoreCopyValue(store,(CFStringRef)k) autorelease];
    sid=values[@"PrimaryService"];
    if(sid.length)break;
   }
   CFRelease(store);
  }
  if(!sid.length)return NULL;
  SCPreferencesRef prefs=SCPreferencesCreate(NULL,CFSTR("1S-UI Desktop"),NULL);
  if(!prefs)return NULL;
  SCNetworkProtocolRef proto=proxies(prefs,sid);
  char *out=NULL;
  if(proto){
   NSDictionary *obj=@{@"service":sid,@"values":subset(proto)};
   if([NSJSONSerialization isValidJSONObject:obj]){
    NSData *data=[NSJSONSerialization dataWithJSONObject:obj options:0 error:NULL];
    if(data)out=strndup(data.bytes,data.length);
   }
   CFRelease(proto);
  }
  CFRelease(prefs);
  return out;
 }
}
int setSettings(char *oldJSON,char *newJSON){
 @autoreleasepool {
  NSDictionary *old=[NSJSONSerialization JSONObjectWithData:[NSData dataWithBytes:oldJSON length:strlen(oldJSON)] options:0 error:NULL];
  NSDictionary *next=[NSJSONSerialization JSONObjectWithData:[NSData dataWithBytes:newJSON length:strlen(newJSON)] options:0 error:NULL];
  if(!old||!next||![old[@"service"] isEqual:next[@"service"]])return 2;
  AuthorizationRef auth=NULL;
  if(AuthorizationCreate(NULL,kAuthorizationEmptyEnvironment,kAuthorizationFlagDefaults,&auth)!=errAuthorizationSuccess)return 1;
  SCPreferencesRef prefs=SCPreferencesCreateWithAuthorization(NULL,CFSTR("1S-UI Desktop"),NULL,auth);
  int result=1;
  if(prefs && SCPreferencesLock(prefs,false)){
   SCPreferencesSynchronize(prefs);
   SCNetworkProtocolRef proto=proxies(prefs,old[@"service"]);
   if(proto){
    if(![subset(proto) isEqual:old[@"values"]])result=2;
    else{
     NSDictionary *prev=(NSDictionary*)SCNetworkProtocolGetConfiguration(proto);
     NSMutableDictionary *values=[NSMutableDictionary dictionaryWithDictionary:prev?:@{}];
     for(NSString *k in fields())values[k]=next[@"values"][k];
     if(SCNetworkProtocolSetConfiguration(proto,(CFDictionaryRef)values) &&
        SCPreferencesCommitChanges(prefs) && SCPreferencesApplyChanges(prefs))result=0;
    }
    CFRelease(proto);
   }
   SCPreferencesUnlock(prefs);
  }
  if(prefs)CFRelease(prefs);
  AuthorizationFree(auth,kAuthorizationFlagDefaults);
  return result;
 }
}

extern void desktopMenu(int);
@interface OneDeskMenu : NSObject
@end
@implementation OneDeskMenu
-(void)act:(NSMenuItem*)item{desktopMenu((int)item.tag);}
@end
void installMenu(void){
 dispatch_async(dispatch_get_main_queue(), ^{
  static OneDeskMenu *owner;
  static NSStatusItem *status;
  if(status)return;
  owner=[OneDeskMenu new];
  status=[[[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength] retain];
  status.button.title=@"1S";
  status.button.toolTip=@"1S-UI";
  NSMenu *menu=[[NSMenu alloc]initWithTitle:@"1S-UI"];
  NSInteger tag=0;
  for(NSString *label in @[@"服务器监控",@"本机代理",@"启动或停止本机代理",@"恢复系统代理",@"退出 1S-UI"]){
    if(tag==2||tag==4)[menu addItem:[NSMenuItem separatorItem]];
    NSMenuItem *entry=[menu addItemWithTitle:label action:@selector(act:) keyEquivalent:@""];
    entry.target=owner;entry.tag=tag++;
  }
  status.menu=menu;
  [menu release];
 });
}
