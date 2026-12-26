// Must be matched:
t("js.direct");
msg( 'js.single-quoted' );
t( "js.escaped \" quote" );
t("still.used");

// Must not be matched:
object.t("not.member-call");
some_t("not.identifier-suffix");
translate("not.translation-function");
t(dynamicKey);
t(`not.template-literal`);
msg ( 'not.whitespace-before-paren' );
