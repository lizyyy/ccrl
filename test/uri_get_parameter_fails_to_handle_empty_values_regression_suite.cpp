//System Includes
#include <map>
#include <string>

//Project Includes
#include <restbed>

//External Includes
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::string;
using std::multimap;

//Project Namespaces
using namespace restbed;

//External Namespaces

TEST_CASE( "uri get parameter fails to handle empty values", "[uri]" )
{
    multimap< string, string > expectation {{"param", "1"}};
    Uri uri_with_value( "http://www.corvusoft.co.uk?param=1" );
    REQUIRE( uri_with_value.get_query_parameters( ) == expectation );
    
    expectation = {{"param", ""}};
    Uri uri_blank_param( "http://www.corvusoft.co.uk?param=" );
    REQUIRE( uri_blank_param.get_query_parameters( ) == expectation );
    
    Uri uri_empty_param( "http://www.corvusoft.co.uk?param" );
    REQUIRE( uri_empty_param.get_query_parameters( ) == expectation );
}

TEST_CASE( "uri get parameter handles bare keys, empty values and repeats", "[uri]" )
{
    Uri uri( "http://www.corvusoft.co.uk?flag&name=&name=bob" );
    const auto parameters = uri.get_query_parameters( );

    const multimap< string, string > expectation {{ "flag", "" }, { "name", "" }, { "name", "bob" }};
    REQUIRE( parameters == expectation );

    //Bare key is present with an empty value.
    REQUIRE( parameters.count( "flag" ) == 1 );
    REQUIRE( parameters.find( "flag" )->second.empty( ) );

    //Repeated key retains every value, in order, including the explicit empty one.
    REQUIRE( parameters.count( "name" ) == 2 );
    auto range = parameters.equal_range( "name" );
    auto iterator = range.first;
    REQUIRE( iterator->second == "" );
    ++iterator;
    REQUIRE( iterator->second == "bob" );
}

TEST_CASE( "uri get parameter ignores empty segments", "[uri]" )
{
    //Leading, doubled and trailing '&' carry no key and must not surface as an
    //empty-named parameter.
    const multimap< string, string > expectation {{ "a", "1" }, { "b", "2" }};
    Uri uri( "http://www.corvusoft.co.uk?&a=1&&b=2&" );
    REQUIRE( uri.get_query_parameters( ) == expectation );
}

TEST_CASE( "uri get parameter preserves percent and plus decoding", "[uri]" )
{
    multimap< string, string > expectation {{ "a.b", "c.d" }};
    Uri encoded( "http://www.corvusoft.co.uk?a%2Eb=c%2Ed" );
    REQUIRE( encoded.get_query_parameters( ) == expectation );

    expectation = {{ "name", "Corvusoft Solutions" }};
    Uri plus( "http://www.corvusoft.co.uk?name=Corvusoft+Solutions" );
    REQUIRE( plus.get_query_parameters( ) == expectation );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
